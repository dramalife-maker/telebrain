## 1. 設定與驗證核心

- [x] 1.1 落實「Mini App listener is opt-in and local」的設定部分（design「設定」）：`miniapp` 區塊三個鍵、預設值、驗證。驗證：設定單元測試涵蓋「Enabling without a public URL is rejected」、port 與 mcp.port 相同、非 https 網址。
- [x] 1.2 落實「Mini App session from Telegram initData」（design「身分驗證與通行證」）：`domain/miniapp` 的 initData 驗證與通行證存放。data-check-string 包含 `signature`（design 已寫明），用含 `signature` 的固定測試向量。驗證：單元測試涵蓋「Owner opens the Mini App」「Tampered init data is refused」「Stale init data is refused」「Another Telegram user is refused」「Refresh extends the session up to eight hours」、未來時間、缺 hash、重複 key、通行證過期、上限 20、清空時機（含「Token stops working after the bot token changes」）。

## 2. 伺服器與路由

- [x] 2.1 [after: 1.1, 1.2] 落實「Mini App listener is opt-in and local」的伺服器部分與「Mini App API is an allowlist behind the token」（design「第二個伺服器」「白名單 API」「頻率限制與存取日誌」「錯誤內容與連線保護」）：第二個 fiber app 只綁 127.0.0.1、靜態檔、白名單路由重用控制台處理函式、Bearer 中介層、頻率限制、Host 檢查、5xx 遮蔽、逾時與連線上限、標頭、body 上限、存取日誌；套用設定時啟停。驗證：路由白名單測試（列出全部路由與表格逐一比對）；controller 測試涵蓋「Missing token is refused」「Route outside the allowlist does not exist」「Session route is rate limited」「Wrong host is refused」「Internal errors are not exposed」、AI 路由的低頻率上限、標頭；契約測試（`GOWORK=off`）涵蓋「Disabled by default」「Enabled listener serves only the Mini App」「Allowed route works with a token」、關閉後不再監聽。
- [x] 2.2 [after: 1.1] 落實「Telegram menu button opens the Mini App」（design「Telegram 選單入口」）。驗證：單元測試以假 Bot API 涵蓋「Enabling sets the menu button」「Disabling restores the default menu button」、失敗不擋儲存。

## 3. 設定頁

- [x] 3.1 [after: 2.1] 落實「Settings page section for the Mini App」（design「設定頁」），加入 settings 搜尋索引。`views/mini/index.html` 先放一個佔位頁（顯示「手機版畫面準備中」並呼叫 `/mini/api/session` 驗證），正式畫面由 `mini-app-ui` 實作。驗證：`scripts/test-views.cjs` 涵蓋「Section shows the running state」、未啟用與啟動失敗的顯示。

## 4. 文件與整體驗證

- [x] 4.1 [after: 2.2, 3.1] `AGENTS.md` 新增 Mini App 段落（第二個伺服器、驗證、白名單、新增路由必須同步白名單測試）；`docs/design/architecture.md` 補上第二個伺服器；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者照設定頁步驟裝好 Cloudflare Tunnel、開啟開關，在手機 Telegram 私訊 bot 點選單按鈕，看到佔位頁且驗證成功；用電腦瀏覽器直接開對外網址，沒有 Telegram 時無法取得資料。（擁有者已驗收 2026-12-06）
