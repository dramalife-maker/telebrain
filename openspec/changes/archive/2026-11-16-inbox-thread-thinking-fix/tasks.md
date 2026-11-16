## 1. 思考中提示正確結束

- [x] 1.1 討論面板送出後以送出前最大的訊息資料庫 id 為基準判斷大腦已回答，不再與 Telegram message_id 比較。驗證：`scripts/test-control-panel.cjs` 新增測試（POST 回傳大 message_id、thread 回傳 id 較小但大於基準的 brain 訊息 → 提示消失；brain 訊息出現前提示保持顯示）並確認修改前失敗；既有測試期望不變；`node scripts/test-control-panel.cjs` 全過。
