## Context

`GrammersUpdateSource::connect` 以 `catch_up: true` 建立 `UpdateStream`，`update_queue_limit` 沿用預設 `Some(100)`。`run_receive_loop` 在開始 `next_message` 前先跑 `operator` 與 `list_dialogs`；迴圈內同步 `try_append_observed`（磁碟）。catch_up 的 `getDifference`／`getChannelDifference` 一次 `extend_update_queue` 超過上限即 drop，日誌出現 `updates were dropped because the update_queue_limit was exceeded`。

相關規格：`mtproto-receive`（收訊生命週期）、下游 `inbox-capture`（append；本 change 不改 capture 規則）。

## Goals / Non-Goals

**Goals:**

- Pump 持續抽 grammers updates，不被 JSONL IO 或 dialogs 列表擋住
- 消除（或改為應用層可觀測策略）grammers 內部因 queue limit 的靜默丟訊
- catch_up 仍可用（離線期間訊息要進 inbox 管線）
- 既有無 session／supervision／whitelist／mention 行為不變

**Non-Goals:**

- 只把 `update_queue_limit` 從 100 改成 1000 當唯一修法
- 關閉 `catch_up` 當唯一修法
- JSONL 去重（另 change `inbox-jsonl-dedup`）
- 改 digest／confirm
- 多程序收訊、跨程序佇列

## Decisions

### Pump 與 consumer 分離

- **Pump task**：迴圈呼叫 `UpdateStream::next`（或 `UpdateSource::next_message` 的快速路徑），將 `NewMessage` 映射為 `ObservedMessage`，`try_send`／`send` 到應用 channel；非訊息 update 快速略過並繼續抽。
- **Consumer task**：從 channel 取 `ObservedMessage`，呼叫既有 `try_append_observed`（含未來 dedup）。
- 兩者以 `tokio::sync::mpsc` 連接；shutdown 時先停 pump 再抽乾或中止 consumer。

替代：維持同步 append——拒絕，會把背壓推回 grammers buffer。

### 啟動順序：先泵浦，側載工作不擋抽流

`list_dialogs` 改為與 pump 並行或延後到 pump 已開始之後（例如獨立 task／首次空檔）。`operator()` 若必須在映射前取得，應在 `stream_updates` 開始灌 catch_up 之前完成，或把映射所需身份在 connect 階段備妥，避免「stream 已在收、卻無人 `next`」的空窗若函式庫在未 `next` 時仍堆積——以「connect 後盡快進入 pump 迴圈」為準則。

### grammers `update_queue_limit` 契約：不在庫內靜默丟

開 `catch_up` 時，單次 difference 批量可超過預設 100。本 change 採用：

- `UpdatesConfiguration { catch_up: true, update_queue_limit: None, .. }`  
  意義：不在 grammers `buffer` 因 limit 丟 update；記憶體風險改由「pump 持續抽 + 應用 channel」吸收。
- 應用 channel 使用**有界**容量（實作選定常數，例如 4096，寫在程式常數與設計契約）；滿時 pump **阻塞 send**（背壓），並 `tracing::warn` 記錄深度／阻塞，便於發現 consumer 過慢。
- **禁止**把「加大到 1000」寫成唯一或主要修補；若日後改回 `Some(n)`，`n` 必須有「≥單次 difference 預期上限」的書面依據。

替代：`Some(1000)` only——拒絕作本 change 的主方案。

### 可觀測性

- 若偵測到應用 channel 高水位或 send 阻塞超過閾值：warn（可含 lag 計數）。
- 回歸：重啟後日誌不應再出現 `updates were dropped because the update_queue_limit was exceeded`（在消費者能追上的前提下）；若仍出現，視為回歸失敗。

## Implementation Contract

**Behavior**

- 重啟／重連後 catch_up 期間，合格訊息仍進入 capture；不再因預設 100 的 grammers queue 靜默丟 update。
- `list_dialogs` 失敗或變慢不阻斷 update 抽流。
- JSONL 寫入延遲不阻斷 `UpdateStream::next`（只阻斷應用 channel 的背壓路徑）。

**Interface**

- Receive 啟動路徑暴露 pump＋consumer（可仍由 `run_receive_loop`／`spawn_receive_if_ready` 編排）。
- `UpdatesConfiguration` 明確設定 `catch_up: true` 與 `update_queue_limit: None`（或等價契約）。
- 應用 channel 有界常數具名。

**Failure modes**

- Consumer 過慢 → channel 滿 → pump 阻塞 → 記憶體上升；以 warn 暴露，不在 grammers 層靜默 drop。
- Session／supervision 耗盡：既有停收訊與告警。
- Channel 關閉／shutdown：兩端乾淨退出。

**Acceptance**

- 單元／整合測試：模擬「慢 consumer」時 pump 仍能持續從 source 取訊息並堆積於應用 channel（或阻塞 send），且測試用 Fake source 不模擬 grammers 靜默 drop。
- 測試：`list_dialogs` 延遲不阻止第一批 observed 被 pump 送出。
- 手動／日誌：重啟後不再出現 grammers `update_queue_limit was exceeded` warn（正常負載）。
- `cargo test` 相關 `telegram_user::receive` 通過。

**Scope**

- In：receive 泵浦架構、UpdatesConfiguration 契約、啟動順序、測試與日誌驗收
- Out：JSONL dedup、digest、關 catch_up、僅調大 100→N

## Risks / Trade-offs

- [`update_queue_limit: None` 記憶體] → pump 必須常駐抽流；應用有界 channel + warn；單用戶 inbox 可接受
- [有界 channel 阻塞導致整體停頓] → 暴露 warn；必要時日後加大常數或優化 append，而非改回庫內靜默丟
- [與 dedup change 交錯] → append 路徑共用 `try_append_observed`；兩 change 可先後 apply

## Migration Plan

- 部署後下次啟動即生效；無需 DB migration。
- 回滾：恢復單迴圈同步 append 與舊 Configuration。

## Open Questions

(none — 方案已於對話確認：分離泵浦 + 不以單純加大 100 為解)
