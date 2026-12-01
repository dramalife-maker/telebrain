## 1. 實作

- [x] 1.1 落實 Requirement「Inbox wizard step」：依 `setup-wizard-skeleton` 確認過的畫面配置，在儲存並啟動後插入收件匣步驟。內容依序為 API ID 與 Hash 申請教學及輸入欄位、手機與驗證碼、需要時的兩步驟驗證密碼、最近對話（私聊和群組分開）勾選、主動建議開關。登入沿用 `/settings/api/user-client/start|code|password`，對話來源沿用 `/settings/api/inbox/recent-dialogs`；若登入成功後最近對話還拿不到，後端要讓它在登入完成後立即可用，或由前端等待連線完成，最長 15 秒並顯示進度。主動建議開關依 `GET /settings/api/setup/agents` 的 inbox 支援旗標決定是否顯示。存檔只改白名單與主動建議。教學文字依實作當下 my.telegram.org 的實際流程撰寫，並在回報中附來源。驗證：`scripts/test-views.cjs` 涵蓋登入後選聊天存檔、兩步驟驗證、claude-code 顯示開關且預設開、codex 不顯示且維持關、跳過不改設定、存檔不動 bot 與大腦設定。
- [x] 1.2 落實 Requirement「Inbox step reachable from settings」：設定頁收件匣區塊加入口；已登入時直接從選聊天開始，並勾好目前的白名單。完成畫面「連接收件匣」項目在已連線且白名單非空時打勾。驗證：test-views 情境。
- [x] 1.3 `Test_SetupInbox_Save_TakesEffectWithoutAnApply` 偶發失敗（記錄在 `.claude/docs/problems/go-setup-inbox-save-test-race.md`）：先延後第 1 則的處理，做出決定性重現；再改成存檔前先等第 1 則已被處理並擋下（例如觀察 dropped 的 log 或計數）。紅綠結果寫進問題紀錄。限時約 30 分鐘，時間到就照實記錄。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make build`、`make test`、`make linter` 通過；`scripts/test-views.cjs` 通過；有改 Go 程式時加跑 `make wire`、`gofmt -l`、`go vet`，以及契約測試第一到十一批以 Go 執行檔跑一次（`GOWORK=off`）。測試不可使用真實 session 檔與真實帳號。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在測試環境（空資料夾的新 exe）走完收件匣步驟：申請教學看得懂、登入成功、勾選聊天後收件匣開始收訊息、主動建議為開啟。
