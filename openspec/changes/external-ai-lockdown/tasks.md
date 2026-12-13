## 1. 實作

- [x] 1.1 落實 design「lockdown_at 欄位」：修改 migration 1797300000 與 `schema.sql`、`mcpclient.Client`／repository 加 `LockdownAt`、repository 新增 `Lockdown`／`RestoreLockdown`／`DismissLockdown`，既有個別開啟改為同時清標記。驗證：暫存資料庫 repository 測試涵蓋情境「Second lockdown keeps earlier time」「Restore enables only locked-down clients」「Manual enable clears the mark」「Enabled with a mark is refused」，以及跳過原本已暫停的。
- [x] 1.2 [after: 1.1] 落實 design「指令 /lockdown」與需求「Lockdown command pauses every active external AI」：`domain/command` 新增 `KindLockdown`、`services/conversation/commands.go` 執行並回覆、不列入 `usage.txt`。驗證：情境「Lockdown pauses active clients」（含之後 gateway 請求 401）「Nothing to pause」、帶參數回用法、資料庫錯誤回失敗訊息；既有「非管理員斜線指令丟棄」測試仍通過。
- [x] 1.3 [after: 1.1] 落實 design「設定頁恢復」與需求「Access is restored only from the settings page」「The lockdown command is explained on the settings page」：API（list 加 `lockdown_at`、restore、dismiss）與「外部 AI 連線」頁橫幅、卡片「緊急暫停」、狀態卡下方提示（圖示優先）；README 加一段；CHANGELOG Added 一句白話。驗證：controller 測試（restore 重複按回 0）、前端測試（情境「Hint is visible」、橫幅顯示與按鈕呼叫）；UI 由工人 content review，擁有者外觀驗收見 2.2。
- [x] 1.4 [after: 1.2, 1.3] 整體驗證：`make build`、`make test`、`make linter`、契約測試（`GOWORK=off`）全綠；全部測試只用暫存資料庫。

## 2. 擁有者驗收

- [ ] 2.1 [after: 1.4] 擁有者在 Telegram 傳 `/lockdown`，回覆筆數正確，已連接的 AI 隨即連不上。驗證：擁有者確認。
- [ ] 2.2 [after: 1.4] 擁有者在設定頁看到橫幅與提示，按「恢復剛才暫停的 AI」後恢復。驗證：擁有者確認。
