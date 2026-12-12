## 1. 實作

- [x] 1.1 落實「Reply draft is strictly checked before an automatic send」：新檢查函式與表格測試（design「檢查」）。驗證：情境「Phone number is rejected」「Multi-line draft with a date passes」與 Example 表。
- [x] 1.2 [after: 1.1] 落實修改後的「Eligibility for an automatic question」「Automatic question is sent with limits」：改送草稿、前綴「（助理代回）」、移除 Writer、雙前綴迴圈防護（design「送什麼」「資格」）。驗證：情境「Draft without a question is not sent」「Successful automatic question」及既有上限情境。
- [x] 1.3 落實「Advice with automatic sends is not auto-resolved」（design「不自動結案」）；若需新欄位先回報 pm1。驗證：情境「Finished conversation stays in the inbox」，無自動送出的建議照舊可結案。
- [x] 1.4 [after: 1.2, 1.3] 落實修改後的「Automatic questions are visible on the Advice」與設定頁說明字樣（design「介面字樣」）。驗證：情境「Card shows the automatic count」的 test-views／test-mini。

- [x] 1.5 落實「Drafts that may be sent automatically see only their own chat」（design「草稿只看自己的聊天」）。驗證：情境「Other chats' suggestions are left out」「Chats without automatic asking are unchanged」，並涵蓋重新評估與群組重新評估。

## 2. 整體驗證

- [x] 2.1 [after: 1.4] 契約測試（`GOWORK=off`）全綠；`make build`、`make test`、`make linter`、`node scripts/test-views.cjs`、`node scripts/test-mini.cjs` 通過；`CHANGELOG.md` Changed 一句白話（自動詢問改為自動送出回覆草稿，前綴「助理代回」，含連結、帳號、長數字或金額的草稿不送；自動送過的建議會留在收件匣等你確認）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在允許自動詢問的聊天開啟功能後，看到「（助理代回）」草稿送出、被擋的草稿有通知、對話結束後建議仍留在收件匣並標示等你確認。