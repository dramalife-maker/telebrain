## Why

專案目錄在 sqlite，現在只能用 Telegram `/project` 管理。一般使用者不會記指令，桌面又已經能管記憶，專案卻看不到、改不到。要派工或切可寫之前，得先繞回聊天。

## What Changes

- 桌面左欄新增「專案」工具：列表、新增、就地改、刪除
- 列表含停用列；可改名稱、路徑、可寫、啟用、說明、aliases、system prompt
- 新增 loopback REST `/api/projects`（同源守衛）；設定模式無 DB 時提示不可用
- 寫入沿用 `resolve_path`（目錄必須存在）與現有 `/project` 同一張表
- Telegram `/project` 指令保留；MCP 仍不能直接寫專案（只 list／propose）

## Capabilities

### New Capabilities

- `desktop-project-catalog`: 桌面專案目錄的 CRUD 與 REST

### Modified Capabilities

- `desktop-app-shell`: 左欄工具改為狀態／日誌／記憶／專案／設定；專案工具不顯示儲存／套用

## Impact

- Affected specs: `desktop-project-catalog`, `desktop-app-shell`
- Affected code:
  - New: （無獨立 crate）
  - Modified: `src/settings/page.html`, `src/settings/handlers.rs`, `src/settings/tests.rs`, `src/projects.rs`, `src/commands.rs`
  - Removed: （無）
