## Why

擁有者決定重新設計 agent／專案／session 的關係（grill-me，2026-12-03）：每個 agent 有自己的「家」作為工作目錄（`01-agent-home` 建立），專案改成 agent 的可存取清單，一個 session 可以同時存取多個專案；拿掉話題綁專案（Q4=B）與專案說明欄位（Q7=A）。本變更讓所有對話類 session 在 agent 的家裡開啟、帶入可存取專案清單，並依清單決定權限。

## What Changes

- 主對話、話題、建議討論的 session 一律以「該 agent 的家」為工作目錄（家的解析由 `01-agent-home` 提供）。資料庫旁的 `.brain` 資料夾保留作為 telebrain 資料夾（心跳清單、收件匣資料），但不再是任何 session 的工作目錄。附件仍存到「工作目錄下的 `.brain\temp\`」，因此落在 `<家>\.brain\temp\`。
- 開新 session 時多一則靜默提示：列出這個 agent 的可存取專案（名稱、絕對路徑、可寫／唯讀、描述），以及記憶檔 `<家>\.brain\MEMORY.md` 的路徑與「可以讀寫」。開場說明、記憶、摘要的既有規則不變。
- 權限閘門：家裡一律可讀寫；可存取專案可讀，可寫專案另可寫入與執行；其他路徑照既有預設閘門。session 必須以「每個工具都先問」開啟（Claude ACP 用 `_meta permissions.ask=["*"]`），閘門才擋得住。
- 拿掉話題綁專案：移除 `/project switch` 與專案預設 system prompt；話題自己的 system prompt 保留，新 session 只送話題這一層。
- 移除 `/task`（擁有者 2026-12-03 確認，不提供替代）：拿掉指令、專案擷取與自動開話題流程；預設開場說明、`/help`、README 中提到 `/task` 的文字一併拿掉；只為 `/task` 開話題用的程式（建立 Telegram 話題）沒有其他呼叫者時刪除。`/close`、`/agent`、`/system`、`/project list/add/writable/remove` 保留；`/project switch`、`/project system` 移除。
- 資料庫（dev:dba 已審）：重建 `sessions` 拿掉 `project_id`（保留 `sessions.agent` 對 `agents(name)` 的外鍵 ON UPDATE CASCADE ON DELETE SET NULL、重建 `idx_sessions_conversation`）；有條件地 `ALTER TABLE projects DROP COLUMN system_prompt`；可重跑；新 DDL 不放進 `schema.sql`。
- 已知影響：Claude Code 依工作目錄存對話紀錄，工作目錄改變後既有 session 無法接續，升級後第一輪會開新 session（擁有者已接受）。

## Non-Goals

- agent 的家、編號、可存取清單、記憶檔與 Agent 頁（`01-agent-home`）。
- 排程、追蹤事項的專案欄位（`03-schedule-agent-projects`）。
- 主動建議分析等隔離回合（維持暫存目錄、全部拒絕）。
- 同一 agent 多個 session 同時寫記憶檔的衝突處理（擁有者接受後寫者覆蓋）。

## Capabilities

### New Capabilities

- `agent-session-home`: 對話類 session 在 agent 的家開啟、可存取專案清單提示、依家與清單決定權限、必須每個工具都先問。

### Modified Capabilities

- `session-system-prompt`: 移除專案預設 system prompt；新 session 只送話題 system prompt。
- `switch-project`: 移除 `/project switch` 全部需求。
- `go-project-system-prompt`: 對齊範圍改為話題 system prompt 與專案 API，拿掉專案切換與專案預設 prompt。
- `desktop-project-catalog`: 專案清單欄位不再含 system_prompt。
- `advice-discussion-session`: 建議討論 session 的工作目錄改為 agent 的家。
- `go-task-close-topics`: 專案可寫閘門改為依可存取清單；移除 `/task` 對齊；`/close` 保留。
- `task-project-routing`: 移除 `/task` 相關需求；agent 接續相關需求保留。

## Impact

- 影響程式：services/brain（openSlot 工作目錄、introduce 提示、ProjectGate／閘門）、services/conversation（`/project switch`、`/task`、`/project system` 指令）、application 與 controllers 的專案 system_prompt 欄位、views 專案編輯欄位、domain/session（Record.ProjectID）、cmd/rdbms/migrate（新 migration）、contract-tests（project switch、task、system prompt 相關測試）。
- 資料庫：`sessions` 重建拿掉 `project_id`；`projects` 拿掉 `system_prompt`。
