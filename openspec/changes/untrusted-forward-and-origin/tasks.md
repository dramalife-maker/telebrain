## 1. 轉寄內文

- [x] 1.1 `domain/untrusted` 加 `SanitizeLines` 與 `LinesBlock`：逐行淨化、保留換行。驗證：`Test_LinesBlock`。
- [x] 1.2 [after: 1.1] 落實「Forwarded text messages carry an FYR source prefix」：`applyForwardPrefix` 淨化來源、原文放進 `UNTRUSTED_FORWARDED_MESSAGE`；沒有文字的轉寄只留那一行。驗證：`services/telegram` 的轉寄表格測試、相簿測試與 `Test_Dispatcher_Handle_ForwardCannotLeaveTheBlock`。
- [x] 1.3 [after: 1.2] `default_briefing.txt` 補區塊名稱。驗證：`go test ./domain/settings/ ./services/brain/`。

## 2. 外部入口

- [x] 2.1 落實「Gateway checks path, host, token, rate and size」：Host 通過後，帶 `Origin` 的請求回 403，記入拒絕紀錄上限；拿掉只記 log 的那段。驗證：`Test_Gateway_Table`、`Test_Gateway_RefusesARequestFromABrowserPage`、連線關閉與拒絕紀錄上限的測試。
- [x] 2.2 [after: 2.1] `docs/subsystems/mcp.md` 更新檢查順序。

## 3. 文件與驗證

- [x] 3.1 [after: 1.3, 2.2] `CHANGELOG.md` `[Unreleased]` 兩句白話。
- [x] 3.2 [after: 3.1] `go test ./domain/untrusted/ ./services/telegram/ ./services/mcpgateway/ ./domain/settings/ ./services/brain/` 全綠。
- [ ] 3.3 [after: 3.2] 擁有者在 Windows 上跑 `make test`、`make linter` 與契約測試。
- [ ] 3.4 [after: 3.3] 擁有者在資料目錄的 `logs` 搜 `external mcp request carries an Origin header`，確認現有的外部 AI 沒有帶 Origin；合併後 Claude Duet 仍連得上。
