## Context

`GrammersUpdateSource` 以 `catch_up: true` 開 update 串流；`spawn_receive_if_ready` 連線成功後進入 `run_receive_loop`，結束即 `return`。實測：重啟後 `get_me`／列對話正常、settings `connected=true`，但長時間零 inbox 寫入，直到強制重啟才恢復。根因類別是 update 串流假活／卡住，不是白名單或 mention 閘門。

## Goals / Non-Goals

**Goals:**

- 偵測 update 串流 idle／stall，逾時後拆掉目前來源並重連
- 非 shutdown 結束時持續重連，不默默退出收訊 task
- 可觀測：`last_update_at`、stall 重連計數；stall 重連打 WARN log
- 單元測試用假 `UpdateSource` 覆蓋 stall→重連、shutdown 不重連、update 重置計時

**Non-Goals:**

- 不新增 settings UI 調整逾時秒數（第一版常數即可）
- 不因 stall 觸發「需重登」supervision Exhausted／disable inbox
- 不改 whitelist／mention／append 閘門
- 不以 `get_me` 成功當作 update 健康（實測 RPC 活著仍可能不吐 NewMessage）
- 不實作 Telegram 推播告警（WARN log + 狀態欄即可）

## Decisions

### Update idle 逾時觸發重連

對 `UpdateSource::next_message`（或底層 `updates.next`）包 `tokio::time::timeout`。預設 idle 上限 **300 秒**（常數 `RECEIVE_UPDATE_IDLE_TIMEOUT`）。逾時視為 stall：WARN log（含 idle 秒數）、結束本輪 `run_receive_loop`（不計入 session failure budget）、外層重連。

任何成功取回的 update（含映射失敗而跳過的 NewMessage、或需在 source 層在拿到 raw update 時觸發）都重置 idle 計時。實作點優先放在 `GrammersUpdateSource::next_message` 的每次 `updates.next` 成功路徑，以及假 source 測試可注入的「tick」。

Alternatives：只在「成功 append」時重置（已拒：安靜時段與閘門過濾會誤判）；用 `get_me` 探活決定是否重連（已拒：與事故不符）。

### 外層 spawn 迴圈非 shutdown 一律重連

`spawn_receive_if_ready` 內：`run_receive_loop` 返回後，若 shutdown 未置位則短暫 backoff（例如 1s）再 `GrammersUpdateSource::connect`；shutdown 才退出 task。連線錯誤仍走既有 `SessionSupervisor` failure budget。

Stall 重連**不**呼叫 `note_failure`（避免誤觸 Exhausted／停用 inbox）。

### ReceiveHub 露出收訊健康欄位

`ReceiveHub` 增加：`last_update_at: Option<DateTime<Utc>>`、`stall_reconnect_count: u64`。每次 raw update 成功推進時更新 `last_update_at`；每次因 stall 進入重連時 `stall_reconnect_count += 1`。

`GET /settings/api/user-client/status` 在既有 `connected` 之外加上：
- `receive_active`（既有 hub 旗標）
- `last_update_at`（RFC3339 或 null）
- `stall_reconnect_count`

設定頁 status 文案可一行顯示「收訊中／最近 update …／stall 重連 N」；無則至少 API 有欄位。

## Implementation Contract

**Behavior**

1. Update 串流連續超過 300 秒無任何成功 `next` → WARN、結束本輪 loop、重連新 client／串流。
2. 重連後可再次消費 NewMessage 並走既有 append 閘門。
3. 應用 shutdown／settings restart → 收訊 task 停止且不再重連。
4. Stall 重連不停用 inbox、不要求重新登入。
5. status API 可讀到 `receive_active`、`last_update_at`、`stall_reconnect_count`。

**Interface / data shape**

- 常數 `RECEIVE_UPDATE_IDLE_TIMEOUT: Duration = 300s`（測試可注入較短 timeout）
- `ReceiveHub` 健康欄位如上
- `GET /settings/api/user-client/status` JSON 增補欄位
- `run_receive_loop`／`spawn_receive_if_ready` 支援 stall 結束原因與重連迴圈（測試可觀測 flags／計數）

**Failure modes**

- 重連 `connect` 失敗：既有 warn + failure budget；耗盡則 disable inbox／告警（不變）
- Stall 本身：只 WARN + 重連，不 disable
- 安靜帳號每 300s 重連一次：可接受成本；不因此誤判需重登

**Acceptance criteria**

- 假 source：idle 超過注入 timeout → 外層重連至少一次；期間有 update 則不重連
- shutdown 置位後不再 connect
- `cargo test` 相關模組通過；手動：卡住情境下 300s 內應出現 stall WARN 並恢復寫入（或測試等價）

**Scope boundaries**

- 範圍內：`receive.rs`／supervision 交互（stall 不進 budget）、settings status、對應測試
- 範圍外：逾時可配置 UI、Telegram 告警、改 capture 閘門、改 catch_up 策略本身

## Risks / Trade-offs

- [風險] 真正長時間無任何 MTProto update 的帳號會每 300s 重連 → 緩解：常數可後續做成設定；重連成本低於假死漏訊
- [風險] timeout 包在 `next_message` 內層 loop 時，非 NewMessage 的 update 也需重置計時 → 緩解：在 `updates.next` 成功處重置，不在 append 成功處
- [風險] 重連瞬間可能漏短窗 update → 緩解：`catch_up: true` 維持；與現況手動重啟同級

## Migration Plan

- 純程式變更；重啟 process 即生效
- 回滾：回復本 change
