## 1. 設定

- [x] 1.1 落實 Requirement「Assistant display name setting」：Config 新增顯示名稱、registry 註冊 `brain.display_name`（預設與驗證：去空白、空白用「助理」、超過 20 字拒絕）、DTO 判斷欄位存在、SaveConfig 缺欄位保留；設定頁原「大腦」區塊改名「助理」並加「顯示名稱」欄位。驗證：單元測試涵蓋「Default name」「Too long」、缺欄位保留、空白回預設；暫存資料庫。

## 2. 使用者可見文字

- [x] 2.1 [after: 1.1] 落實 Requirement「Operator-facing text uses the display name」的 Go 部分：telebrain 自送到 Telegram 或回給控制台、且指稱助理的文字（招呼語、狀態與錯誤訊息；不含「大腦」的佔位文字不變）改用顯示名稱；逐一區分送給 agent 的文字（提示、簡報、MCP 工具說明、排程草稿給 AI 的指示）維持不變。驗證：單元測試涵蓋「Startup greeting」、「Agents do not learn the name」（開新 session 送出的提示不含顯示名稱）。
- [x] 2.2 [after: 1.1] 落實同一 Requirement 的控制台部分：views 中使用者可見的「大腦」改由顯示名稱填入（標題列、各頁說明與提示），設定頁左欄區塊固定「助理」，存檔後即時更新不需重新整理。驗證：`scripts/test-views.cjs` 新增「Custom name in the header」「Settings section keeps its title」與存檔後即時更新情境，既有斷言「大腦」文字的情境改為預設「助理」，全部通過；並以 grep 確認 views 內不再有寫死給使用者看的「大腦」。

## 3. 文件與整體驗證

- [x] 3.1 [after: 2.1, 2.2] `AGENTS.md` 補顯示名稱一句；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨；契約測試（`GOWORK=off`）全綠，斷言「大腦」使用者可見文字的契約情境改為預設「助理」。

## 4. 擁有者驗收

- [ ] 4.1 [after: 3.1] 重啟後控制台與 Telegram 啟動招呼語都顯示「助理」；到設定 → 助理把顯示名稱改成別的名字存檔，標題列立即換成新名字，下次重啟的招呼語也用新名字。
