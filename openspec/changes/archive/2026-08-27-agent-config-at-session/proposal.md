## Why

執行期把 `agents` 表載進記憶體後就不再重讀；直接改 SQLite（或設定頁存檔但未 apply）後，新開的 ACP session 仍用舊 profile／command／model。操作員改 `crm-devops` 這類 worker 時被迫重啟整支 process。

## What Changes

- 在真正開／重建 ACP session 時，依 agent 名稱從 `agents` 表讀取當前列（profile、command、args、model、effort、enabled），並依該列組出 backend 後再 `open_session`／成功路徑的 `resume`
- 聊天路徑（`ensure_slot`／`/agent`／`/reset` 觸發的重建）與排程路徑（每次 `open_session`）共用同一套「從 DB 解析 agent」邏輯
- 既有 live slot 不因 DB 變更而中途換 agent；下一輪需要新建或強制重建時才吃新列
- **非 BREAKING**：對外聊天／MCP API 形狀不變；僅「agents 列何時生效」的時機改變

## Capabilities

### New Capabilities

- `agent-config-at-session`: 開／重建 ACP session 時以 SQLite `agents` 列為真相來源組出 backend 與 model／effort

### Modified Capabilities

- `settings-web-ui`: 放寬「執行中外部改設定一律等到 apply」——`agents` 表的變更在下一次開／重建 session 時即可生效，不必先 apply-and-restart

## Impact

- Affected specs: `agent-config-at-session`（新）, `settings-web-ui`（delta）
- Affected code:
  - New: `src/agents/resolve.rs`（或同等模組：從 DB 列組 `AgentConfig`／backend）
  - Modified: `src/brain.rs`, `src/scheduler.rs`, `src/db/settings.rs`, `src/main.rs`, `src/agents/acp.rs`（若需從動態 config 建構 backend）, 既有 brain／scheduler 測試
  - Removed: （none）
