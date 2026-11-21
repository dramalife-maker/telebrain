## Why

第四批刻意略過了專案權限閘門與 resume 重新推導，Go 版因此搬 `/task` 時只能以單元測試驗證唯讀專案的寫入閘門（安全審查判為 HIGH）。`/project list/add/writable/remove` 與專案目錄 API 也沒有契約測試。這一批在 Rust 版補上，讓 Go 版的閘門與專案管理有黑箱驗證。

## What Changes

- 第六批契約測試，對應以下 Requirement：
  - `task-project-routing`：「Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag」、「Resuming a project-scoped thread session re-derives cwd from the persisted project_id」、「Resuming an agent-scoped thread session re-derives backend and model/effort from the persisted agent」、「An agent removed or disabled before resume falls back to the brain's default agent」。
  - `desktop-project-catalog`：「Desktop project catalog CRUD」、「Project catalog API is loopback REST」。
  - `/project list`、`/project add`、`/project writable`、`/project remove` 的回覆與資料效果，依 Rust 版 `src/commands.rs` 與相關 spec 的 scenario。
- 擴充假 agent：可依腳本送出 `session/request_permission`（指定 kind 與 title）並記錄 telebrain 的允許／拒絕回應；harness 可讀取 audit log（經既有 API 或在暫存資料庫唯讀查詢）。

## Non-Goals

- codex 後端（一律 bypass，不受閘門約束）。
- 排程、收件匣、同步、附件、主動建議討論。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第六批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第六批測試檔
  - Modified: contract-tests/ 的 harness、假 agent、README.md
  - Removed: none
