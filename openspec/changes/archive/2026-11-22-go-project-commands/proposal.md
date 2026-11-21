## Why

`contract-tests-batch6` 對最新 go-rewrite（c00e769）只剩 `Test_ProjectSlash_ListAddWritableRemove` 失敗：Go 版只搬了 `/project switch` 與專案預設系統提示詞，`/project list`、`add`、`writable`、`remove` 還回「尚未支援」。

## What Changes

- `/project list`、`/project add`、`/project writable`、`/project remove`：管理員限定，解析、回覆文字與資料效果比照 Rust 版 `src/commands.rs`、`src/projects.rs`；`remove` 的資料效果與 `DELETE /api/projects/{id}` 相同；寫入走既有的 project application command 並發布事件。

## Non-Goals

- 專案資料表 schema 調整（`lower(name)` 唯一索引等列在 `go-db-cleanup`）。

## Capabilities

### New Capabilities

- `go-project-commands`：Go 版 `/project` 管理子命令需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-project-commands（新）
- Affected code（go-rewrite 分支）:
  - Modified: services/conversation/（`/project` 解析）、application/project/（如需新命令）
  - Removed: none
