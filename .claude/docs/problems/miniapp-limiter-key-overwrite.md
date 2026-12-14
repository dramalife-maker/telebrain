# Mini App 登入限流的 key 被後續請求覆寫

- 狀態：已解決（d72c5517，隨 v0.34.0 發布）。
- 症狀：`Test_Session_IsRateLimited` 偶發失敗（第 31 次登入得到 401）；正式環境「每個位址每分鐘 10 次登入」可能誤擋或漏擋。
- 發現：五號做 external-mcp-gateway 時跑 `make test` 撞到。

## 第 1 輪

- 原因：`controllers/miniapp/controller.go` 的 `clientAddress` 回傳 `ctx.Get("CF-Connecting-IP")` 的字串。Fiber 預設非 Immutable，這個字串指向請求緩衝區，被當成 `limiter.windows` 的 map key，之後的請求會覆寫它（實測 key 變成 `"192.0.2.77.3"` 等）。
- 改動：回傳前 `strings.Clone`。
- 驗證：`limiter_keys_test.go` 依序用多個位址登入後檢查 key 不變；拿掉 Clone 時轉紅。
- 注意：Fiber handler 裡從 `ctx.Get`／`ctx.Params`／`ctx.Query` 取得、會跨請求保存（map key、goroutine、快取）的字串都要 Clone。外部 MCP 入口用 net/http，不受影響。
