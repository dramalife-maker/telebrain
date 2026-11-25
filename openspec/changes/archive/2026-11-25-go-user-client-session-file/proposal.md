## Why

Go 版上線後，使用者在設定頁重新登入 Telegram 使用者帳號時失敗：`連線 Telegram 失敗：load: unmarshal: invalid character 'T' looking for beginning of value`。原因是 Go 版的 session 檔名與 Rust 版 grammers 的 session 相同，都是資料目錄下的 `telegram_user.session`。Go 讀到 Rust 留下的舊檔時，把它當 JSON 解析而失敗，登入流程直接中斷。`go-user-client` 規格原本要求獨立檔案，實作時沿用了舊檔名。

## What Changes

- Go 版 session 改用獨立檔名 `telegram_user.gotd.session`，與 Rust 舊檔不衝突。
- 讀到無法解析的 session 檔時，視為「尚未登入」：狀態回報需要登入，登入流程照常送出驗證碼，並以新的 session 覆蓋寫入；不再讓登入失敗。啟動時記一次警告，只寫檔名，不寫內容。
- 收件匣的「session 有效」判斷改用新檔名。

## Non-Goals

- 轉換 Rust 的 grammers session。
- 刪除使用者本機的舊 session 檔（使用者已把舊檔改名為 `telegram_user.session.rust-bak`）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `go-user-client`：session 檔名獨立，無法解析的檔案視為尚未登入。

## Impact

- Affected specs: go-user-client
- Affected code: `services/userclient/`（session 路徑、載入錯誤處理、登入流程）、`AGENTS.md`、相關測試
