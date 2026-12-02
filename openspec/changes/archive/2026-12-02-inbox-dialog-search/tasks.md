## 1. 後端

- [x] 1.1 落實 Requirement「Dialog search over the whole account」：`services/userclient` 加分頁讀對話（每頁 100、上限 1000，沿用 `dialogList` 與 peers/users 記錄）、連線內 5 分鐘快取、斷線清除；query handler 與 `GET /settings/api/inbox/search-dialogs`。驗證：單元測試涵蓋跨頁找到、chat id 完全相符、上限 50 筆、q 空白或過長 400、未連線、快取命中不再叫 Telegram、斷線後快取失效、flood wait 訊息；預期轉綠的新契約測試：未連線回 `connected` false、q 不合法 400。

## 2. 前端

- [x] 2.1 [after: 1.1] 落實 MODIFIED Requirement「Settings can edit whitelists manually and from recent chats」：`views/js/settings/inbox.js` 已監聽排最上方；本地沒符合時防抖後呼叫 search-dialogs（顯示搜尋中、錯誤訊息）；搜尋無結果時顯示「用 Chat ID 加入」（整數驗證、私訊／群組、顯示名稱、重複不加、沿用即時儲存佇列與失敗還原）。驗證：test-views 涵蓋規格五個情境、搜尋失敗提示、連續輸入只送最後一次；既有收件匣情境不放寬斷言。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] `make build`、`make test`、`make linter`、`make wire` 通過；`scripts/test-views.cjs` 通過；`make contract-test` 全綠；`spectra validate inbox-dialog-search`。
