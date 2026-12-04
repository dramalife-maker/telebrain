## 1. 資料庫

- [x] 1.1 前提：`01-agent-home` 已套用並 commit。新增 migration（不寫進 schema.sql，見 .claude/docs/problems/todo-connectors-rebuild-blocked.md）：重建 `sessions` 拿掉 `project_id`，保留 `agent` 對 `agents(name)` 的外鍵 ON UPDATE CASCADE ON DELETE SET NULL 並重建 `idx_sessions_conversation`；有條件執行 `ALTER TABLE projects DROP COLUMN system_prompt`；以 `pragma_table_info` 判斷可重跑。驗證：migration 測試（暫存資料庫，依 dev:dba 清單）——兩欄位已移除、索引存在、`sessions.agent` 外鍵仍在且改名會連動、`foreign_key_check` 為空、列數不變、跑兩次無變化。

## 2. session 在 agent 的家

- [x] 2.1 [after: 1.1] 落實 Requirement「Conversation sessions run in the agent home」與「Advice sessions start without home context」：主對話、話題、建議討論開 session 時工作目錄改為 agent 的家（由 01-agent-home 的解析取得），不再使用資料庫旁 `.brain`；附件照舊存到工作目錄下 `.brain\temp`；移除 Record.ProjectID 的使用。驗證：services/brain 單元測試涵蓋「Default home」「Custom home」「Advice session works in the agent home」與附件路徑落在 `<家>\.brain\temp`。
- [x] 2.2 [after: 2.1] 落實 Requirement「New sessions are told their projects and memory file」：開新 session 送一則靜默提示列出可存取專案與記憶檔路徑；接續的 session 不再送。驗證：單元測試涵蓋「Two projects listed」、沒有可存取專案時的文字、接續時不送。
- [x] 2.3 [after: 2.1] 落實 Requirement「Permissions follow the home and the accessible projects」與 `go-task-close-topics`「Project writable gate parity」：閘門只管改檔工具：目標路徑（正規化＋連結解析）都在家或可寫專案內才放行，否則拒絕並記稽核；讀取、Bash、MCP、Skill、ToolSearch 一律放行（擁有者 2026-12-03 選 A）；只有 Claude ACP 以 `_meta permissions.ask=["*"]` 開啟，codex／cursor／agy 照舊。驗證：閘門單元測試涵蓋「Write to a read-only project is refused」「Memory file is writable」「Link escape is refused」「Execute on a writable project is allowed」，以及 Skill、ToolSearch、MCP 工具放行；ACP 開啟參數測試斷言 ask 設定。

- [x] 2.5 [after: 2.3] 對話 session 閘門對 `AskUserQuestion`、`ExitPlanMode` 維持拒絕（與改版前預設閘門相同）；README 中「agent 只碰得到註冊過的專案」改寫為現行規則（可讀任何位置、改檔限家與可寫專案、Bash 不受限）。驗證：閘門單元測試斷言兩者被拒；README 內容審查。

## 3. 拿掉專案綁定與專案說明

- [x] 3.1 [after: 2.1] 落實 `switch-project` 的移除、`session-system-prompt`「A freshly created underlying session receives both system prompt layers」、`go-project-system-prompt`「Project API parity」與「Project switch and system prompt command parity」、`desktop-project-catalog`「Desktop project catalog CRUD」：移除 `/project switch` 與專案預設 system prompt 指令（改回未知指令回覆）、新 session 只送話題 system prompt、專案 API 與控制台專案欄位拿掉 system_prompt；控制台「對話紀錄」的「專案」欄與專案頁的對話紀錄區塊一併拿掉；群組缺權限的啟動錯誤訊息不再提「任務 topic」。驗證：單元測試涵蓋「Thread layer is sent」「Removed project commands」；`scripts/test-views.cjs` 專案編輯不再有 system_prompt 欄位；契約測試（`GOWORK=off`）中 project switch 與專案 system prompt 相關情境刪除或改寫，`Test_System_SetOverwriteClearAndSend` 通過。

## 4. 移除 /task

- [x] 4.1 [after: 3.1] 落實（擁有者 2026-12-03 已確認移除、不提供替代） `task-project-routing` 與 `go-task-close-topics`「Task command parity」的移除：拿掉 `/task` 指令與專案擷取流程，訊息改回未知指令回覆；`/help` 不再列出 `/task`；`domain/settings/default_briefing.txt` 與 README 中提到 `/task` 的文字拿掉；只供 `/task` 使用的建立話題程式（`Messenger.OpenThread`、`OpenTask` 等）沒有其他呼叫者時刪除；`/close`、`/agent`、`/system`、`/project list/add/writable/remove` 保留不動。驗證：單元測試涵蓋 `/task` 回未知指令、`/help` 不含 `/task`、`/close` 仍可關閉話題；grep 確認開場說明與 README 不再提到 `/task`；契約測試中 `/task` 相關情境刪除，其餘全綠。

## 5. 文件與整體驗證

- [x] 5.1 [after: 2.2, 2.3, 3.1] `AGENTS.md` 更新 session 工作目錄、專案清單提示、閘門規則與移除的指令；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨，`scripts/test-views.cjs` 通過，契約測試（`GOWORK=off`）全綠。

## 6. 擁有者驗收

- [x] 6.1 [after: 5.1] 重啟後（第一輪會開新 session）在主對話請大腦列出可存取的專案、讀一個唯讀專案的檔案（成功）、試著改它（被拒）、更新自己的記憶檔（成功）。（擁有者已驗收 2026-12-04）
