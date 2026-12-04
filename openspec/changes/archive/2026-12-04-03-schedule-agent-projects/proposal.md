## Why

Agent 架構改版（擁有者 2026-12-03 grill-me 決定）：agent 有自己的家，專案改為每個 agent 的可存取清單，拿掉話題綁專案。排程與追蹤事項目前也各自指定一個專案（`project_id`），在該專案資料夾執行；擁有者決定（Q8 = A）一併拿掉，改用 agent 的家與它的可存取清單。本變更依賴 `01-agent-home`（agent 編號、家、`agent_projects` 表）與 `02-agent-session-home`（在家中工作、可存取專案清單提示與權限閘門）。

## What Changes

- Agent 排程與追蹤事項執行時，工作目錄改為該 agent 的家，並使用 `02-agent-session-home` 的可存取專案清單提示與權限閘門；提醒（static）排程不變。
- 拿掉排程與追蹤事項的專案欄位：資料表 `schedules.project_id`、`followups.project_id`，MCP 工具 `schedule_add`、`schedule_edit`、`followup_add` 的 `project` 參數，REST API 的 `project_id`／`project` 欄位，排程控制台的「專案」欄位與建立卡片帶的 `project`，排程草稿的專案。
- Migration：先把排程與追蹤事項上（agent、專案）的組合加入 `agent_projects`，再重建 `schedules`、`followups` 拿掉 `project_id`。原本指定專案的排程升級後仍能存取該專案。

## Non-Goals

- 不改提醒排程的行為。
- 不改排程權限處理方式以外的執行流程（模型覆寫、MCP 掛載、回覆位置照舊）。
- 不處理 `/task`（另案）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `schedule-management`: 排程不再有專案欄位；agent 排程在 agent 的家執行並使用其可存取專案。
- `schedule-console`: 排程詳情與建立卡片拿掉「專案」。
- `async-mcp-followup`: `followup_add` 不再接受 `project`；追蹤事項在 agent 的家執行並使用其可存取專案。

## Impact

- 影響程式：services/scheduler（agent.go、followup.go 的工作目錄與提示）、services/mcp（schedule_tools.go、followup_tools.go、server.go 的 `project` 參數）、application／controllers 的排程與追蹤事項 API、domain 的排程與追蹤事項欄位、views/js/schedule（詳情與建立卡片）、排程草稿（scheduledraft）、cmd/rdbms/migrate（新 migration）、scripts/test-views.cjs、契約測試。
- 資料庫：重建 `schedules`、`followups` 拿掉 `project_id`；資料搬到 `agent_projects`。dev:dba 已審（SQL 見 design.md）。新 DDL 不放進 schema.sql。
