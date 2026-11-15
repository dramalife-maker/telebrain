## 1. 總覽收件匣入口

- [x] 1.1 實作「Inbox entry on Overview」：`index.html` 的 `#overview-aside` 於 agent 進行中之上新增收件匣區塊（標題 13px/600、摘要 12px `#52525B`、連結樣式比照總覽既有連結）；`status.js` 把 `refreshShell` 取得的 `GET /api/inbox` 結果交給總覽渲染（不另發請求）；未啟用隱藏、失敗顯示 `無法載入收件匣`、0 時 `都處理完了`。驗證：`scripts/test-control-panel.cjs` 涵蓋 Pending items（含過期不計入）、Open the inbox、Inbox disabled、讀取失敗、0 筆，並斷言總覽載入時 `/api/inbox` 請求次數未因此增加；1440 與 390 截圖存 repo 外、無文件層級水平溢位；`docs/design/implementation-gap.md` 註明總覽收件匣入口完成。

