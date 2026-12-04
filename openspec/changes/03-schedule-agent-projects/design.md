## Context

排程（`services/scheduler/agent.go`）與追蹤事項（`services/scheduler/followup.go`）目前以 `project_id` 決定工作目錄（有專案用專案路徑，否則用大腦工作目錄），每次開新 session、不接續。`01-agent-home` 新增 agent 編號、家（`home_dir`）與 `agent_projects`；`02-agent-session-home` 讓對話 session 以 agent 的家為工作目錄，並以可存取專案清單提示與閘門控制存取。

## Goals / Non-Goals

**Goals:**

- 排程與追蹤事項與對話 session 用同一套「家＋可存取專案」機制。
- 拿掉所有排程與追蹤事項的專案欄位。
- 升級後原本指定專案的排程不失去該專案的存取。

**Non-Goals:**

- 提醒排程、模型覆寫、MCP 掛載、回覆位置的行為。
- `/task`。

## Decisions

### 重用 02 的機制

agent 排程與追蹤事項開 session 時，工作目錄取該 agent 的家（`01-agent-home` 的解析規則），開場提示附上 `02-agent-session-home` 的可存取專案清單。權限用無人值守規則（擁有者 2026-12-04 選 B）：讀取放行；改檔限家與可寫專案；agent 有任一可寫專案時放行指令，否則拒絕；MCP 全部放行（含擁有者自己的 MCP、Skill、ToolSearch，擁有者 2026-12-04 決定）；`AskUserQuestion`、`EnterPlanMode`、`ExitPlanMode` 拒絕。Claude ACP 帶 `permissions.ask=["*"]`，codex／cursor／agy 照舊。指令看不出在哪個資料夾執行，所以放行指令後唯讀專案擋不住指令改檔；助理可用 `schedule_add` 建立排程，提示注入能走到這條路徑（含呼叫擁有者的 MCP），擁有者已接受此風險。

### Migration（dev:dba 已審）

在單一 migration 內、依序：

1. 守衛：`schedules` 已無 `project_id` 欄位時整段跳過（`pragma_table_info`）。
2. 搬資料（`schedules.project_id` 仍存在時才執行）：

```sql
INSERT OR IGNORE INTO agent_projects (agent_id, project_id)
SELECT a.id, x.project_id
FROM (SELECT agent_type, project_id FROM schedules WHERE project_id IS NOT NULL AND agent_type IS NOT NULL
      UNION SELECT agent_type, project_id FROM followups WHERE project_id IS NOT NULL) x
JOIN agents a ON a.name = x.agent_type
JOIN projects p ON p.id = x.project_id;
```

   `agent_type` 為 NULL 或找不到 agent 的列略過。

3. 以 `rebuildTable` 重建 `schedules`、`followups`，新表 DDL 依現行結構寫死（只去掉 `project_id`；`template_id` 已不存在），複製時欄位清單取自現況，現況出現未定義欄位時 migration 失敗並回滾；`after` 重建 `idx_schedules_due`、`idx_followups_due`、`idx_followups_pending_notify`。兩表沒有被外鍵參照，`rebuildTable` 可用。
4. `foreign_key_check` 為空（`rebuildTable` 已逐表檢查）。

新 DDL 不放進 schema.sql（見 .claude/docs/problems/todo-connectors-rebuild-blocked.md）。沒有安全的 down。本 migration 必須排在 `01-agent-home` 的 migration（建立 `agent_projects`、agents 編號）之後。

### 拿掉的介面

- MCP：`schedule_add`、`schedule_edit`、`followup_add` 移除 `project` 參數與說明；呼叫帶 `project` 時當作未知參數依現有規則處理（不得靜默綁定）。
- REST：建立、編輯、讀取排程不再有 `project_id`／`project`；追蹤事項 API 同。
- 控制台：排程詳情移除「專案」欄位，建立卡片不帶 `project`。
- 排程草稿：給草稿 agent 的 context 不再列專案，草稿 JSON 不含 `project`。

## Implementation Contract

**Behavior**：agent 排程與追蹤事項在 agent 的家執行，能依 agent 的可存取清單讀寫專案；排程與追蹤事項的所有介面不再出現專案。升級前指定專案的排程，升級後該專案在其 agent 的清單中。

**Interface / data shape**：`schedules`、`followups` 無 `project_id`；`GET /api/schedules/{id}` 無 `project_id`；MCP 工具 schema 無 `project`。

**Failure modes**：agent 的家無法建立或不存在時，該次執行失敗並照現有規則回報到聊天（不退回專案資料夾或大腦工作目錄）。

**Acceptance criteria**：見 tasks；migration 測試涵蓋組合搬移正確、NULL agent 與未知 agent 略過、欄位已移除、索引存在、`foreign_key_check` 為空、列數不變、重跑無變化（暫存資料庫）。

**Scope boundaries**：In：排程與追蹤事項的工作目錄、提示、閘門、欄位、介面、migration。Out：提醒排程、`/task`、對話 session（02 處理）。

## Risks / Trade-offs

- [schedule 指定的專案原本是工作目錄，改為清單存取後 agent 要用路徑操作] → 開場清單列出路徑；擁有者已接受。
- [同一 agent 的排程與對話共用家與記憶檔] → 擁有者已接受後寫覆蓋的風險。

## Migration Plan

- 升級時自動執行；升級前備份由既有 backup.go 處理。無 down。
