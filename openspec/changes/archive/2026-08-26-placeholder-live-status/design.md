## Context

Chat 觸發輪次目前在 `Brain::run_prompt` 先送佔位「…」，等 `session.prompt()` 結束後再 `edit` 成最終回覆。等待期間佔位不動。ACP 已有 `AgentThoughtChunk`／`ToolCall`，但 `translate_update` 丟掉 thought，且 `EventSink` 實作只收集 `TextChunk`，未驅動狀態編輯。舊 Python 設計曾以 `ToolEvent` + 節流 `edit` 更新狀態字；Rust 版尚未接上。

## Goals / Non-Goals

**Goals:**

- 全部 chat 觸發、使用者可見佔位訊息的輪次，依 ACP 活動更新粗粒度狀態字
- 無活動約 15 秒提示「仍在處理」；約 5 分鐘提示「可能卡住」且不 `cancel`
- `edit` 節流，避免 Telegram flood
- bypass 啟用時狀態字仍符合既有 bypass 前綴契約

**Non-Goals:**

- 不串流最終回覆草稿或思考內容到 Telegram
- 不顯示工具名／路徑／指令
- 不因長靜默自動 `session.cancel()`
- 不為排程背景執行新增使用者可見佔位（排程本來就沒有這條 UX）
- 不調整正式回覆／`send_message` relay 語意

## Decisions

### 狀態機掛在佔位訊息擁有者，由 EventSink 驅動

在 `run_prompt`（及任何同等「送佔位 → prompt → edit 最終回覆」路徑）建立一個與該輪佔位 `message_id` 綁定的狀態編輯器，作為（或包住）該 session 的 `EventSink`。收到可辨識活動事件時更新相位並重置無活動計時；獨立的心跳任務依無活動時長升級相位。

替代方案：在 ACP 層直接打 Telegram——捨棄，因違反 adapter 邊界且無法統一節流與 bypass 前綴。

### AgentEvent 擴充 thought，ToolEvent 只當活動訊號

`translate_update` 將 `SessionUpdate::AgentThoughtChunk` 對應到新的 `AgentEvent` 變體（例如 `ThoughtChunk`，可不帶內文或帶了也不渲染）。`ToolEvent` 仍翻譯，但 UI 只映射到「執行工具中…」，不讀 title／command。

替代方案：只靠 ToolEvent、忽略 thought——捨棄，因長思考階段會沒有工具事件，狀態會假死。

### 粗粒度文案與固定門檻

| 相位 | 觸發 | 文案（plain） |
|------|------|----------------|
| initial | 送出佔位 | `…` |
| thinking | thought 事件 | `思考中…` |
| tooling | tool 事件 | `執行工具中…` |
| still_working | 距上次活動 ≥ 15s | `仍在處理…` |
| maybe_stuck | 距上次活動 ≥ 300s | `可能卡住，若太久可再傳一則或稍後重試` |

活動事件（thought／tool；可選：非空 TextChunk 也算活動以重置計時，但不因此改成「思考中／工具中」以外的文案）重置無活動計時。從 still_working／maybe_stuck 若再收到 thought／tool，回到對應活動相位。`edit` 最短間隔 2 秒；相同文案不重送。回合結束停止心跳並用最終回覆覆蓋佔位（既有行為）。

替代方案：可設定門檻——捨棄，YAGNI；常數即可，日後若要再做成設定。

### 長靜默只提示不取消

maybe_stuck 僅改佔位文字，不呼叫 `cancel`，也不另開錯誤收尾。理由：無法可靠區分「真卡住」與「長時間無串流的合法工作」。

### bypass 前綴

若 process 級 bypass 旗標為開，每次寫入狀態文案前加上與 `permission-bypass-mode` 一致的可見 bypass 標記（最終回覆／既有 audit 標示契約不變）。

## Implementation Contract

**Behavior**

- 使用者在 chat 觸發輪次看到佔位後，依上表相位看到粗粒度狀態；正式回覆仍覆蓋同一則訊息。
- 5 分鐘無 ACP 活動後僅見「可能卡住…」提示；該輪 session 繼續跑到自然結束或既有錯誤路徑。

**Interface / data shape**

- `AgentEvent` 新增 thought 變體；`translate_update` 對 `AgentThoughtChunk` 回傳該變體而非 `None`。
- 狀態編輯器對外：綁定 `(chat_id, placeholder_message_id, bypass_prefix_fn)`；方法含 `on_event`、啟動／停止無活動監視、回合結束清理。
- 相位文案為上表固定字串；時間常數：`IDLE_HINT_SECS = 15`、`STUCK_HINT_SECS = 300`、`EDIT_MIN_INTERVAL = 2s`。

**Failure modes**

- 狀態 `edit` 失敗：記 warn，不中斷 `prompt()`；後續仍可再試或最終 `edit`。
- 無 thought 的 agent：可能長時間停在 `…` 直到 15s 進入「仍在處理…」（可接受）。
- 佔位 `send` 失敗：維持現況（整輪直接 return）。

**Acceptance criteria**

- 單元測試：狀態機在 thought／tool／15s／300s／活動重置／節流（相同文案不 edit、間隔不足跳過）的轉換。
- 單元測試：`translate_update` 對 `AgentThoughtChunk` 產生 thought 事件。
- 單元測試或整合斷言：bypass 開時狀態文案帶前綴。
- `cargo test` 相關模組通過。

**Scope boundaries**

- In：chat 觸發、有使用者可見佔位的 `run_prompt` 路徑（含 `/task` topic 執行）。
- Out：排程背景執行、串流預覽、工具名顯示、自動 cancel、設定檔門檻。

## Risks / Trade-offs

- [Telegram flood] → 2s 節流 + 同文案不重送
- [誤報卡住] → 只提示不 cancel；文案不宣稱已失敗
- [無 thought 的 profile] → 仍有 15s／300s 心跳；tool 事件仍可進「執行工具中」
- [與最終 edit 競態] → 回合結束先停心跳／丟棄待送狀態 edit，再寫最終回覆
