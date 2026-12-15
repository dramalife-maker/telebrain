## 1. 實作

- [x] 1.1 新增 `inbox.analysis_agent` 設定、儲存檢查、改名跟隨與立即生效
- [x] 1.2 背景分析改用分析用的 agent
- [x] 1.3 主控台加上分析用 Agent 下拉選單
- [x] 1.4 摘要分類一次問多則、JSON 答案、漏掉的單獨再問
- [x] 1.5 摘要失敗後不重問已分類的訊息

## 2. 驗證

- [x] 2.1 Go 單元測試
- [x] 2.2 契約測試、主控台與 Mini App 的 Playwright 測試與 linter（需在本機跑）

## 3. 合併後補強

- [x] 3.1 落實「The console offers only agents that can analyse the inbox」：下拉把不能分析收件匣的 agent 停用並註明；已存的值照常顯示；查不到支援與否時不擋。驗證：主控台 Playwright 測試涵蓋三個 scenario，加上預設「跟助理相同」與 agent 改名後下拉跟著改。
- [x] 3.2 補測試：同一個 Digest 對同一則判為「不是待辦」的訊息成功跑兩次，分類器第二次仍被問到（inbox-digest「Classified messages are not asked again after a failed run」的 SHALL be dropped once the digest is saved）。驗證：`go test ./services/inbox/...`；拿掉 `digest.classified = nil` 時轉紅。
- [x] 3.3 [after: 3.1, 3.2] `make test`、`make linter`、主控台 Playwright 測試全綠。
