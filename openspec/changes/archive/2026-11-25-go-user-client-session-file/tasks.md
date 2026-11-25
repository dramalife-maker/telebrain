## 1. 修正

- [x] 1.1 落實 Requirement「Session file is separate and tolerates unreadable content」：`userclient.SessionFileName` 改為 `telegram_user.gotd.session`；登入（`RequestCode`、`Finish`）與連線載入遇到無法解析的 session 時視為空 session（例如包一層 storage：載入失敗回 `session.ErrNotFound`，並記一次只含檔名的警告），寫入時覆蓋；`SessionFiles.Valid` 對無法解析的檔回 false；AGENTS.md 與 `.gitignore` 確認新檔名不會進版控。驗證：單元測試涵蓋「新檔名」「無法解析的檔不阻擋登入且被覆蓋」「啟動時新檔不存在、舊 `telegram_user.session` 能以 gotd 解析時一次性改名為新檔並沿用」「舊檔是 Rust 格式時不搬、不改、不刪」「狀態回報需要登入」；以 Rust grammers 格式的假檔（任意非 JSON 位元組）做 fixture。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 匯出後以 go.work 建置成功；契約測試第一到十一批以 Go 執行檔跑一次全綠；`gofmt -l`、`go vet` 乾淨。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在重建並重啟後的系統匣版本設定頁登入 Telegram 使用者帳號，確認登入成功、重啟後仍是已登入、收件匣開始收訊。
