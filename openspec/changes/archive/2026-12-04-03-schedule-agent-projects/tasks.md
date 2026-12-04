## 1. Migration

- [x] 1.1 依 design.md「Migration（dev:dba 已審）」新增 migration（排在 `01-agent-home` 的 migration 之後）：守衛 `schedules.project_id` 已不存在時跳過；先以 design.md 的 SQL 把（agent、專案）組合 `INSERT OR IGNORE` 進 `agent_projects`，再以 `rebuildTable` 重建 `schedules`、`followups`（欄位清單取 `sqlite_master` 現況、只去掉 `project_id`）並重建 `idx_schedules_due`、`idx_followups_due`、`idx_followups_pending_notify`；新 DDL 不放進 schema.sql。驗證：`cmd/rdbms/migrate` 測試（暫存資料庫，以舊 migration 重播出升級前狀態）涵蓋組合搬移正確且無重複、`agent_type` 為 NULL 與未知 agent 略過、兩表無 `project_id`、三個索引存在、`foreign_key_check` 為空、列數不變、`Up` 跑兩次無變化。

## 2. 執行與介面

- [x] 2.1 [after: 1.1] 落實 Requirement「Agent schedule triggers execute via the catalog agent」與「Due followups run a fresh short-lived agent」：services/scheduler 的 agent 排程與追蹤事項依 design.md「重用 02 的機制」改以 agent 的家為工作目錄，開場附 `02-agent-session-home` 的可存取專案清單，權限用 design 的無人值守規則（選 B）；家無法使用時該次執行失敗並照現有規則回報。驗證：scheduler 單元測試涵蓋「Agent schedule runs in the agent home」「Followup runs in the agent home」、家無法使用時回報失敗；閘門單元測試涵蓋無可寫專案時指令被拒、有可寫專案時指令放行、家與可寫專案外改檔被拒、任意 MCP（含非內建）與 Skill、ToolSearch 放行、AskUserQuestion 被拒；Claude ACP 開啟參數帶 ask 設定。
- [x] 2.2 [after: 1.1] 落實 Requirement「Schedule record fields and validation」「Shared schedule creation validation」「Panel edits the schedule rule and kind」「Schedule draft from a sentence」「Brain can create cancel and list followups via MCP」：依 design.md「拿掉的介面」，domain、repository、application、controllers 拿掉排程與追蹤事項的專案欄位；MCP `schedule_add`、`schedule_edit`、`followup_add` 移除 `project` 參數與說明；排程草稿 context 不列專案、草稿不含 `project`。驗證：單元與 controller 測試涵蓋「Schedules carry no project」、`PUT` 不帶 `agent` 清掉 agent 欄位、MCP 工具 schema 無 `project`、草稿 context 不含專案；契約測試（`GOWORK=off`）中涉及排程專案的斷言改為新行為後全綠。
- [x] 2.3 [after: 2.2] 落實 Requirement「Read-first schedule fields」與「Create the confirmed schedule」：views/js/schedule 移除詳情的「專案」欄位與建立卡片的 `project`。驗證：`scripts/test-views.cjs` 既有排程詳情與建立情境改為無專案，新增斷言詳情不出現「專案」、建立請求不含 `project`，全部通過。

## 3. 文件與整體驗證

- [x] 3.1 [after: 2.1, 2.3] `AGENTS.md` 排程與追蹤事項段落改寫為在 agent 的家執行、使用可存取專案；`CHANGELOG.md` Unreleased 一句白話；README「權限模型」的排程段落與 MCP `project_list` 說明（不再寫「只有列在這裡的專案 agent 碰得到」）改為現行規則；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨，`scripts/test-views.cjs` 通過。

- [x] 3.2 [after: 3.1] README 架構段過時文字改為現行（一般對話 session 在 agent 的家執行、不再有任務 session）；刪除 `domain/permission` 中已無正式程式呼叫的 `Permits`／`Allows`／`Trigger`（先 grep 確認無呼叫者）。驗證：README 內容審查；`make build`、`make test`、`make linter` 通過。

- [x] 3.3 [after: 3.2] 無人值守閘門（排程與追蹤事項）拒絕改 agent 家裡的 `.claude\settings.json`、`.claude\settings.local.json`、`.mcp.json`（正規化＋連結解析後比對，大小寫不敏感），並記稽核；記憶檔與 skill 仍可改；主對話閘門不變（擁有者 2026-12-04 選 A）。驗證：閘門單元測試涵蓋三個檔各被拒、經連結指到這三個檔也被拒、`.brain\MEMORY.md` 與 `.claude\skills\x\SKILL.md` 仍放行、主對話改 `.claude\settings.json` 仍放行。

- [x] 3.4 [after: 3.3] 無人值守閘門擴大為拒絕改 agent 家裡整個 `.claude\`、`.agents\` 資料夾（含 skills、hooks 腳本、agents 檔）與 `.mcp.json`，並記稽核；`.brain\` 記憶仍可改；主對話與 Agent 頁的 skill 編輯不受影響（擁有者 2026-12-04 選 A）。驗證：閘門單元測試涵蓋 `.claude\skills\x\SKILL.md`、`.claude\hooks\x.js`、`.claude\agents\y.md`、`.agents\skills\x\SKILL.md` 被拒，經連結指入也被拒，`.brain\MEMORY.md` 放行，主對話改 `.claude\skills\x\SKILL.md` 放行。

- [x] 3.5 [after: 3.4] 鎖定範圍延伸：家裡任何深度的 `.claude`、`.agents`、`.cursor` 資料夾都比照 3.4 拒改並記稽核。其餘殘留（有可寫專案時指令可改任何檔、既有連結指到可寫專案、hook 呼叫放在可寫專案的腳本）屬規則 B 已接受範圍，留待之後的 sandbox。驗證：閘門單元測試涵蓋 `<家>\sub\.claude\skills\x\SKILL.md` 與 `<家>\.cursor\hooks.json` 被拒、`<家>\sub\notes.md` 放行。

## 4. 擁有者驗收

- [x] 4.1 [after: 3.1] 升級重啟後，原本指定專案的 agent 排程仍能處理該專案（在 Agent 頁看到該專案已在對應 agent 的清單）；排程詳情不再有「專案」；建一個會呼叫擁有者自己 MCP 工具的 agent 排程，觸發後該工具確實被執行（Claude）。（擁有者已驗收 2026-12-04）
