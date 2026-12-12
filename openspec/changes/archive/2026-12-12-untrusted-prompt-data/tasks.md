## 1. 實作

- [x] 1.1 分類器把訊息放進 `<message>` 區塊並說明是資料。驗證：情境「Message sits in a message block」「Message cannot close the message block」。
- [x] 1.2 討論附註的快照放進 `<snapshot>` 區塊並說明不要照做。驗證：情境「Snapshot sits in its block」「Snapshot cannot close its block」。
- [x] 1.3 排程觸發與 followup 說明工具結果只是資料。驗證：情境「Scheduled run says tool results are data」「Followup run says tool results are data」。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3] `make build`、`make test`、`make linter`、契約測試通過；`CHANGELOG.md` Changed 一句白話。 2026-12-12 pm2 合併 PR #4 時驗收（build、test、契約全過）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 收件匣照常把請求判成待辦；討論建議時大腦照常引用來源訊息。 2026-12-12 擁有者指示封存，觀察項目未逐項確認。
