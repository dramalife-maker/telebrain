## Why

`contract-tests-batch4`（main 7c98eb3）在 Rust 版全綠，Go 版 16 個全部失敗。其中 8 個屬於專案與系統提示詞：Go 版沒有 `/api/projects`、`/project`、`/system`，也沒有專案工作目錄與兩層系統提示詞的注入。`/task` 依賴專案，因此先搬這一份。

## What Changes

- 專案資料：`projects` 表的讀寫（application／domain／repository）、`/api/projects`（形狀比照 Rust 版），寫入後發布對應事件主題。
- `/project switch <名稱>`、`/project switch none`、專案預設系統提示詞的設定與清除（`Test_ProjectSystem_SetClearAndReject`），名稱錯誤時不改 session，切換保留 agent。
- `/system`：設定、覆寫、清除 thread 系統提示詞，設定時立即送到 live session。
- session 以專案路徑為工作目錄；新建或重建的 session 收到專案與 thread 兩層系統提示詞。
- 行為與文字比照 Rust 版 `src/commands.rs`、`src/brain.rs`、`src/db/`。

## Non-Goals

- `/task`、`/close`、forum topic（下一份 `go-task-close-topics`）。
- 依專案 writable 旗標閘門權限（契約測試尚未涵蓋）。

## Capabilities

### New Capabilities

- `go-project-system-prompt`：Go 版專案、`/project`、`/system` 與兩層系統提示詞需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-project-system-prompt（新）
- Affected code（go-rewrite 分支）:
  - New: domain／application／controllers 的 project、必要的 migration、指令處理與測試
  - Modified: services/brain/、services/conversation/、routers/、cmd/server/wire.go
  - Removed: none
