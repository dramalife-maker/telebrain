## 1. 實作

- [x] 1.1 落實 Requirement「Inbox settings edit watched chats in place」「Settings page manages inbox whitelist, digest times, and retention」「Settings can edit whitelists manually and from recent chats」：`views/index.html` 收件匣分頁改為私訊／群組／摘要與保留／帳號連線（分頁名稱帶已勾選數，勾選後即時更新）；私訊、群組各自顯示工具列（搜尋框、已勾選數、重新取得清單）與該類型清單，搜尋文字兩頁共用，帳號搜尋結果依類型放進各自分頁；未連線時兩頁都顯示「前往帳號連線」；「用 Chat ID 加入」類型預設為目前分頁；「主動建議」卡片移到「摘要與保留」最上方，維持勾選即存並標示立即生效。`views/js/settings/inbox.js` 依此調整（勾選即存、排隊與失敗還原邏輯不變），`views/js/settings/readfirst.js` 與 `docs/design/frontend.md` 的收件匣分頁描述同步。驗證：`scripts/test-views.cjs` 既有收件匣情境改用新分頁，新增情境——私訊頁只列私訊、群組頁只列群組；勾選後分頁名稱數字更新；在群組頁打開「用 Chat ID 加入」預設為群組；主動建議在摘要與保留頁勾選即存；未連線時兩頁都顯示前往帳號連線。`scripts/test-views.cjs` 全部通過。

## 2. 擁有者驗收

- [ ] 2.1 [after: 1.1] 重啟後打開設定 → 收件匣：頂端分頁為私訊／群組／摘要與保留／帳號連線，私訊與群組分開列出且可勾選，主動建議在摘要與保留。
