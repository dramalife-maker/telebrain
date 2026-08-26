## Why

長時間 AI 回合期間，Telegram 佔位訊息一直停在「…」，使用者無法分辨還在處理還是行程已卡住。需要依 ACP 活動訊號更新粗粒度狀態，並在長時間無活動時只提示、不強制中斷。

## What Changes

- 全部 chat 觸發輪次（一般對話、`/task` topic 等走同一套 placeholder → `prompt()` 的路徑）在等待回覆期間，依 ACP 事件與無活動計時編輯佔位訊息狀態字
- 粗粒度狀態：思考中、執行工具中、仍在處理、可能卡住（不顯示工具名或思考內容）
- ACP 翻譯補上 thought 類事件；狀態 `edit` 節流；正式回覆仍覆蓋同一則佔位訊息
- 長靜默只警示，不對該輪呼叫 `cancel`

## Capabilities

### New Capabilities

- `placeholder-live-status`: 佔位訊息依 ACP 活動與無活動門檻更新粗粒度存活狀態

### Modified Capabilities

- `permission-bypass-mode`: bypass 啟用時，狀態佔位訊息仍須帶 bypass 前綴（與「反覆編輯的 status message」契約對齊）

## Impact

- Affected specs: `placeholder-live-status`（新）、`permission-bypass-mode`（delta）
- Affected code:
  - Modified: `src/brain.rs`, `src/agents/acp.rs`, `src/agents/base.rs`
  - New: （若抽出狀態機模組）例如 `src/placeholder_status.rs`；否則邏輯留在 `src/brain.rs`
  - Removed: （none）
