## 1. Bot API 網址覆寫

- [x] 1.1 落實 Requirement「Telegram Bot API base URL override」：在建立 Telegram adapter 處讀取 `TELEBRAIN_TELEGRAM_API_URL`，有值時驗證為 http／https 並套用為 teloxide Bot 的 API 基底（確認 `getMe`、`telegram_method_url` 等自組網址的路徑也跟著改），無效值讓啟動失敗並指名此變數；使用時記一筆只含主機的警告；未設定時行為不變。驗證：`src/chat/telegram.rs` 測試以本機假 HTTP server 斷言 `getMe` 打到覆寫網址、無效值的錯誤訊息、未設定時使用官方網址（修改前失敗）；`cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib` 通過。
