## Why

建議討論回合裡，Claude Code 可以讀已註冊專案資料夾內的檔案（`services/brain/advice.go` 的讀取閘門）。擁有者把 telebrain 自己的 repo（`E:\workspace\github\telebrain`）也註冊成可寫專案，所以討論回合讀得到 `telebrain.db`（含 bot token、MCP token 與 Provider 環境變數）、使用者帳號的 session 檔、log。這類回合的 prompt 含有別人寫的訊息，雖然不能連網、不能寄訊息給別人，但機密內容不應該進入受不可信內容影響的回合。2026-11-30 擁有者同意先補這個缺口。

## What Changes

- 不可信回合的讀取閘門，即使檔案位於已註冊的專案資料夾內，也一律拒絕讀取下列機密檔：
  - 資料庫：`*.db`、`*.db-wal`、`*.db-shm`、`*.db.bak-*`、`*.brain-replied`
  - 登入 session：`*.session`、`*.session.tmp`、`telegram_user*.session*`
  - 環境設定：`.env`、`.env.*`
  - 任何路徑段為 `logs`、`webview` 的檔案
- 搜尋類工具也不得回傳這些檔案的內容。
- 被拒絕的讀取寫進稽核紀錄，與其他越權嘗試相同。
- 一般回合（擁有者直接與大腦對話）不受影響。

## Impact

- 影響規格：`go-inbox-advice`。
- 影響程式：`services/brain/advice.go`（讀取閘門）、必要時 `services/agent/acp` 的路徑判斷、測試。
