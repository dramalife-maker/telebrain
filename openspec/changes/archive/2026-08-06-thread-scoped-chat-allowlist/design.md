## Context

入站白名單今日停在 chat × user：`ChatConfig.allowed` 映射到 `TelegramAdapter` 的 `allowed_users_by_chat`，在 `_on_message` 靜默丟棄未授權訊息。Session 與回覆路由早已以 `(chat_id, thread_id)` 為鍵，但收訊關卡不看 thread。共用群若只想在特定 forum topic 啟用 bot，目前無法表達。

出站（`send_message`）刻意不重驗 `config.chat.allowed`（見 `agent-reply-channel`）；本變更延續該原則。

## Goals / Non-Goals

**Goals:**

- 可選地將每個 allowed chat 的入站範圍限縮到一組 forum topic（thread）
- 省略 `thread_ids` 時行為與現況完全相容
- 設定語意清楚：General 用 `null`，不用 Telegram 的 `1` 當「允許主話題」寫法
- 失敗模式與現況一致：未放行靜默丟棄，只寫本機 warning log

**Non-Goals:**

- 不做 user × thread 矩陣（同一 chat 內不同 user 各有不同 topic 清單）
- 不做 `/task` 新開 topic 的自動繼承／動態白名單
- 不在 `send_message`、排程回報等出站路徑重驗 thread 白名單
- 不改 mention 規則、ACP 工具 permission gate、或 session 生命週期

## Decisions

### Decision: 可選 `thread_ids` 掛在 `ChatAccess`

在既有 `ChatAccess`（`user_ids`、`require_mention`）上新增可選欄位 `thread_ids: list[int | None] | None`（或等價：缺省／`None` = 不限制）。非空清單才啟用 thread 過濾。

- 替代：頂層另建 `allowed_threads` 結構 → 與現況「每個 chat 一份 access」不一致，拒絕。
- 替代：強制每個群都填 `thread_ids` → 破壞相容，拒絕。

### Decision: 適配層傳完整 access，在收訊關驗 thread

`App` 建構 `TelegramAdapter` 時不再只傳 `{chat_id: user_ids}`，改傳足以判斷 thread 的結構（例如每個 chat 的 `user_ids` + 正規化後的允許 thread 集合，或整份 `ChatAccess`）。`_on_message` 順序：chat 存在 → sender ∈ user_ids →（若該 chat 有 thread 限制）訊息的內部 `thread_id` ∈ 允許集合；否則靜默丟棄。

純判斷宜抽成可單測的 helper（例如比對 `incoming_thread_id(...)` 結果與設定集合），避免邏輯只埋在 handler 裡。

### Decision: General 用 `null`；字面 `1` 視為無效設定

內部已把 Telegram General 的 `message_thread_id=1` 正規成 `thread_id=None`。設定中允許主話題時寫 `null`（YAML null）。若使用者把字面整數 `1` 寫進 `thread_ids`，設定載入 **fail fast**（ValidationError），避免「以為開了 General、實際永遠對不上」的靜默錯誤。

### Decision: `/task` 新 topic 不做繼承

有 `thread_ids` 的 chat 裡，`/task` 開出的新 topic id 若未預先列入，後續訊息會被丟棄。`group_id` 個人 admin 群通常不設 `thread_ids`，不受影響。動態繼承留待未來若有實證痛點再做。

## Implementation Contract

**Behavior**

- 省略 `thread_ids` 的 chat：白名單行為與變更前相同。
- 設了非空 `thread_ids` 的 chat：僅當訊息的內部 `thread_id` 落在清單（含 `null` = General）時，已通過 user 白名單的訊息才進入 inbox／後續路由；否則 warning log 後丟棄，使用者端無回覆。
- Slash 指令與一般文字同一關卡；不另開例外放行未列 thread。

**Interface / data shape**

```yaml
chat:
  allowed:
    -1009876543210:
      user_ids: [123456789]
      require_mention: true
      thread_ids: [42]          # optional
      # thread_ids: [null, 42]  # General + topic 42
```

- Config：`ChatAccess.thread_ids` 可省略；若出現則長度 ≥ 1，元素為 `int | None`，且不得含 `1`。
- Adapter：建構參數承載 per-chat thread 限制；與 `incoming_thread_id` 同一內部表示比對。

**Failure modes**

- 設定含 `1`、空 `thread_ids: []`、未知欄位：載入失敗。
- 執行期未放行：靜默丟棄 + warning（含 chat、user、thread、允許清單資訊，風格對齊既有丟棄 log）。

**Acceptance criteria**

- Config 單元測試：省略／允許特定 thread／含 `null`／拒絕 `1`／拒絕空清單。
- Adapter／收訊測試：允許 topic 進 inbox；未列 topic 不進；省略 `thread_ids` 時任意 thread 仍進；General（API `1` → 內部 `None`）僅在清單含 `null` 時進。
- `config.example.yaml` 註解只說明欄位是什麼（一行用途），不堆操作教學。

**Scope**

- In scope：config 模型、adapter 入站過濾、建構接線、example YAML、上述測試。
- Out of scope：出站重驗、`/task` 繼承、user×thread 矩陣、README 長篇教學（可選一句指向 example）。

## Risks / Trade-offs

- [Risk] `/task` 在已限 thread 的共用群開新 topic 後「像壞掉」 → Mitigation：spec／design／example 註明須預先列入；personal `group_id` 不設限制即可繼續用 `/task`。
- [Risk] 設定寫 `1` 以為開了 General → Mitigation：fail fast 拒絕 `1`。
- [Trade-off] 靜態清單比繼承簡單，但 topic 重建後 id 變了要手動改 config。

## Migration Plan

- 既有 `config.yaml` 不需改動（省略 = 舊行為）。
- 要限 topic 的共用群：在該 chat 的 access 加上 `thread_ids` 後重載程序。
- Rollback：拿掉 `thread_ids` 欄位即回復 chat 級白名單。

## Open Questions

（無——discuss 已收斂。）
