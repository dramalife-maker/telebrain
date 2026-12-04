## 1. 資料表

- [x] 1.1 依 design.md「agent 編號與重建」「agent_projects」與「Migration Plan」新增 migration（新 DDL 不進 schema.sql）：sessions 去外鍵重建 → agents 重建（id 取原 rowid、home_dir）→ 建 agent_projects 與索引 → 搬移 sessions 的 agent＋project 配對（agent 為 NULL 用 brain.agent）→ sessions 補回外鍵重建；每步可重跑。落實 Requirement「Agents have a stable id and a home」的資料部分與「Agent accessible projects」的「Upgrade keeps topic projects reachable」。驗證：migration 測試依 dev:dba 清單（id 等於原 rowid、sequence、刪最大後新增取新 id、配對正確無重複、sessions.agent 外鍵與改名串聯、foreign_key_check 為空、列數相符、Up 兩次無變化、home_dir 相對路徑被拒）；暫存資料庫。

## 2. 存檔與家

- [x] 2.1 [after: 1.1] 落實 Requirement「Saving settings preserves unchanged agents」（以 id 比對、改名同一交易更新所有名稱引用、未帶 home_dir 不清空）與「Agents have a stable id and a home」（依 design.md「家的解析」：家解析、自訂家驗證）、「Agent accessible projects」（存檔寫入、刪除串聯）。驗證：repository 與 domain 單元測試涵蓋「Renaming keeps identity and references」「Default home uses the id」「Missing folder refused」「Deleted id is not reused」「Select projects」、刪除 agent 或專案時清單同步。
- [x] 2.2 [after: 2.1] 落實 Requirement「Agent memory file」與「Agent page shows home skills」與「Agent page warns about an unignored memory folder」的 API：記憶檔讀寫（64 KB 上限、建立 .brain）、家內 skill 清單（frontmatter 解析失敗用資料夾名稱、不列全域）、agent 列表回傳 id、home_dir、home、projects、gitignore_warning。驗證：controller 測試涵蓋「Too large」、記憶檔不存在回空字串、「Project skill listed」、全域 skill 不列出、git 提醒（以暫存 git 工作樹測試；無 git 時不提醒）。

- [x] 2.3 [after: 2.2] 安全小修（pm2 驗收時安全審查發現）：列 skill 清單時，每個 skill 資料夾與 `SKILL.md` 先經連結解析並確認仍在家的 skills 資料夾內才讀取；在家外（例如 junction 指出去）的項目不讀內容、不列出。驗證：controller 測試建立指到家外的 junction，清單不含它、也不讀到家外檔案內容。

- [x] 2.4 [after: 2.3] 記憶檔 API 比照 skill：`<家>\.brain` 與 `MEMORY.md` 連結解析後必須仍在家裡，否則讀寫都拒絕。驗證：controller 測試以 junction 讓 `.brain` 指到家外，讀與寫都被拒、家外檔案不變。

## 3. 控制台

- [x] 3.1 [after: 2.2] 落實 Requirement「Agent page layout」與「Agent home skills can be managed」「Agent memory file」的控制台部分，版面依擁有者確認的原型 `dist/proto/agent-e.html`：左清單（啟用燈號、名稱、擅長、助理使用中標記）；詳情分身分／模型／工作環境／記憶／Skill 五段；記憶與 skill 列點擊或新增 skill 時從右側開抽屜（路徑、skill 名稱與說明、內容編輯、大小與未儲存標示、儲存／還原、skill 另有刪除且要確認），未儲存關閉要確認；刪除 agent 的確認說明同名重建是新的 agent 與新的家。後端補 skill 讀取、建立、儲存、刪除 API（名稱 1–64 個小寫字母數字連字號、不可重複、64 KB 上限、codex 放 `.agents\skills` 其他放 `.claude\skills`、路徑不可離開 skills 資料夾）。以工作樹既有的 UI 改動為起點修改。驗證：controller 測試涵蓋「Create a skill」「Invalid name refused」「Delete a skill」與路徑逃逸被拒；`scripts/test-views.cjs` 涵蓋「Open a skill in the drawer」「Unsaved changes on close」「Edit memory from the console」、專案勾選存檔。

## 4. 文件與整體驗證

- [x] 4.1 [after: 3.1] `AGENTS.md` 補 agent 編號、家、記憶檔與 agent_projects；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨，`scripts/test-views.cjs` 通過；契約測試（`GOWORK=off`）全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 重啟後在 Agent 頁把 crm-devops 的家設成 `E:\workspace\zhaizhai\crm-tools`，看得到 crm update skill；新增一個 agent 確認家在 `agents\<編號>`；改名後記憶與專案清單仍在；編輯記憶檔存檔後檔案內容正確。（擁有者已驗收 2026-12-04）
