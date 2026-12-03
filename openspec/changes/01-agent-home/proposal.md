## Why

擁有者希望每個 agent 有自己專屬的「家」：一個固定的工作資料夾，裡面放它自己會更新的記憶檔與 skill，並可指定可存取的專案。例如 crm-devops 住在 `E:\workspace\zhaizhai\crm-tools`，直接用該專案裡的 crm update skill。現在 agent 只有名稱、Provider、模型、Effort、擅長、啟用，名稱是資料表主鍵，在設定改名等於刪除再新增，資料夾若以名稱命名會在改名或中文名稱時出問題。

這是 agent 架構三份規格的第一份：本份建立資料表、家、記憶檔與 Agent 頁；第二份 `02-agent-session-home` 讓 session 在家裡工作並存取多個專案；第三份 `03-schedule-agent-projects` 調整排程與追蹤事項。歸 v0.16.0。

## What Changes

- agents 加不變的編號（建立時配發、不重複使用）與「家」路徑（空白＝預設 `<資料庫旁>\agents\<編號>\`，自訂時必須是已存在的絕對路徑資料夾）。
- 新增 agent 與專案的對應（每個 agent 可存取的專案清單）。升級時把既有話題綁專案的配對（sessions 的 agent＋project_id）搬進清單。
- 設定存檔改以編號比對 agent：改名保留編號與家，並在同一交易更新所有以名稱引用 agent 的地方（排程、追蹤事項、建議討論 session、`brain.agent`）。
- 記憶檔位置固定為 `<家>\.brain\MEMORY.md`。
- Agent 頁：「家」欄位（顯示實際路徑）、可存取專案勾選、家裡的 skill 清單（可新增、編輯、刪除，只管家裡的 `.claude/skills` 與 `.agents/skills`，不列全域）、記憶檔編輯；記憶與 skill 在右側抽屜編輯（擁有者確認原型 agent-e）；家是 git 專案且 `.brain/` 未被忽略時提醒。
- `.gitignore` 加 `/agents/`（agent 記憶屬私人資料）。
- 本份不改 session 的工作目錄與權限（第二份處理）。

## Non-Goals

- telebrain 不自動修改使用者專案的 `.gitignore`。
- 刪除 agent 時不刪除它的家資料夾。
- 不做中央 skill 庫或替 agent 掛外部 skill 資料夾。
- 不做測試對話。
- 同一 agent 多個 session 同時寫記憶檔的衝突不處理（擁有者接受）。

## Capabilities

### New Capabilities

- `agent-home`: agent 的編號、家、記憶檔、可存取專案清單，以及 Agent 頁的對應設定、skill 清單與記憶檔編輯。

### Modified Capabilities

- `go-session-storage`: 設定存檔改以編號比對 agent，改名保留編號並同步更新名稱引用。

## Impact

- 資料庫（dev:dba 已審）：重建 agents（`id INTEGER PRIMARY KEY AUTOINCREMENT`、`name UNIQUE`、`home_dir`），期間暫時移除再補回 `sessions.agent` 外鍵；新增 `agent_projects`；搬移 sessions 的 agent＋project 配對。新 DDL 不寫入 schema.sql。
- 影響程式：domain/settings（agent 結構與驗證）、database/repository（agents 存取、改名交易、agent_projects、記憶檔）、controllers/settings 與 routers（記憶檔與 skill 清單 API）、views/js/settings/agents.js、cmd/rdbms/migrate、.gitignore。
