<tl;dr>
**何時要想起這則：** 寫 HTTP client 且密鑰放在 URL 中（例如 Telegram Bot API 的 `/bot<token>/<method>`），或把 Rust 版移植到 Go 時。
**不要做：**
- 不要把 `*url.Error` 或其 `Error()` 字串直接寫進日誌或回傳給上層。
- 不要只在部分錯誤路徑做遮罩，所有回傳路徑必須共用同一個 redact。
**要做：**
- 用 `errors.As` 取出 `*url.Error`，回傳時只保留 `urlErr.Err`。
- 把訊息中殘留的 token 字串替換為 `***`，並以單元測試斷言錯誤字串不含 token。
**意圖：** 密鑰（bot token、MCP token）絕不出現在日誌與回報中。
**自問：** 這個 error 字串會不會含有 URL、path 或 query 中的密鑰？
</tl;dr>

## 使用者為何希望這樣改（意圖）

密鑰不得進入日誌或任何回報內容。

## 問題描述

Go 改寫版 `services/telegram/client.go` 呼叫 Telegram Bot API，網址格式為 `{base}/bot<token>/<method>`。`httpClient.Do` 失敗時回傳的 `*url.Error`，其 `Error()` 字串包含完整網址。程式以 `slog.WarnContext(..., "error", err)` 直接記錄該 err，bot token 因此寫入日誌。

此問題是 commit 之後由自動安全審查 hook（security-guidance）發現的。Rust 版原本已有遮罩（scheduler 的 redact），移植時未一併搬過來。

## 錯誤原因

- `net/http` 的 `*url.Error.Error()` 會把完整請求 URL 放進訊息。
- token 位於 URL path 中，不在 header 中，因此只遮罩 header 無效。
- 移植時只搬了業務流程，沒有搬 Rust 版既有的遮罩行為。

## 解決方法

- 錯誤回傳前以 `errors.As` 取出 `*url.Error`，改回傳 `urlErr.Err`（不含 URL）。
- 對訊息中殘留的 token 字串做替換，改為 `***`。
- 所有錯誤路徑都經過同一個 redact：建立請求、`Do`、讀取回應、解碼、API 回傳 `ok:false`。
- 單元測試三種情境：連線被拒、無法解析的 base URL、API 回傳 `ok:false`。每種都斷言錯誤字串不含 token，且 `errors.As` 取不到 `*url.Error`。
- commit：go-rewrite `f110372`。

## 避免方法

- 任何把密鑰放進 URL 的 HTTP client，錯誤回傳前必須去掉 URL。
- 移植 Rust 至 Go 時，必須檢查 Rust 版既有的遮罩並一併搬移。
- 驗收時 grep `slog.*err`，並檢查是否有把含 token 的 URL 組字後記錄。

## 相關檔案

- `services/telegram/client.go`
- `services/telegram/client_test.go`
- worktree：與主工作目錄同層的 `telebrain-go`（分支 `go-rewrite`）

---

<tl;dr>
**何時要想起這則：** 在 git worktree 中執行 Spectra 指令、在 worktree 改 `openspec/` 或 `contract-tests/`、或要 commit 時。
**不要做：**
- 不要在 worktree 修改 `contract-tests/` 或 `openspec/`，兩邊會分歧並產生合併衝突。
- 不要用 `git add -A` 整包加入，兩邊的變更必須分別 stage。
**要做：**
- Go change 的規格放在 main 的 `openspec/changes/`；`spectra archive` 在 main 執行，產生的 `openspec/` 變更 commit 在 main。
- 在 worktree 跑契約測試時設定 `GOWORK=off`（`contract-tests/` 是獨立 module，不在 `go.work` 內）。
- go-rewrite 定期 `git merge main` 以取得 `contract-tests/` 的更新。
**意圖：** Go 改寫不打亂共用工作目錄，且 main 的契約測試修正能定期合進 Go 分支。
**自問：** 這個檔案該 commit 在 main 還是 go-rewrite？
</tl;dr>

## 使用者為何希望這樣改（意圖）

Go 改寫放在獨立 worktree，不影響共用工作目錄；契約測試以 main 為準，由 go-rewrite 定期合併取得。

## 問題描述

Go 改寫的程式位於 worktree 與主工作目錄同層的 `telebrain-go`（分支 `go-rewrite`）。在 worktree 執行 spectra 指令時，`openspec/` 會對應回主工作目錄（main）。因此 change 的規格與 tasks 出現在 main，而程式碼在 worktree。

## 錯誤原因

Spectra 的 `openspec/` 路徑解析到主工作目錄，與 git worktree 的檔案位置分離。不先確認路徑對應，容易把規格寫進 worktree 或把程式 commit 到錯誤分支。

## 解決方法

- Go change 的規格與 tasks 寫在 main 的 `openspec/changes/`。
- 程式在 worktree 驗收，並 commit 到 `go-rewrite`。
- `spectra archive` 在 main 執行，產生的 `openspec/` 變更 commit 在 main。
- `contract-tests/` 只在 main 修改，go-rewrite 以 `git merge main` 取得。
- 在 worktree 跑契約測試時設定 `GOWORK=off`。

## 避免方法

- 不在 worktree 修改 `contract-tests/` 或 `openspec/`。
- commit 時分兩邊各自 stage，逐檔確認 staged 清單。

## 相關檔案

- 與主工作目錄同層的 `telebrain-go`（worktree，分支 `go-rewrite`）
- `openspec/changes/`（main）
- `contract-tests/`（main）
- `go.work`

---

<tl;dr>
**何時要想起這則：** 關閉 agent／子行程（ACP、CLI wrapper）並要求連子行程一起結束時。
**不要做：**
- 先關 stdin 再殺行程樹。
- 用只殺主行程的方式（如 `Process.Kill()`）處理會再 spawn 子行程的 agent。
**要做：**
- 先終止整個行程樹（Windows `taskkill /F /T /PID`、其他平台對行程群組送 SIGKILL），再關 stdin。
- 用會再 spawn 子行程的假 agent 寫測試，確認先紅（子行程殘留）再綠。
**意圖：** 關 agent 不能留下殘留行程。
</tl;dr>

## 使用者為何希望這樣改（意圖）

Go 版關閉 agent 時，連帶由 agent 啟動的子行程也必須結束，避免殘留行程占用資源或鎖檔（Rust 版有行程樹清理）。

## 問題描述

go-agent-registry 實作行程樹終止時，若先關 stdin，遇到「stdin 結束就退出」的 agent 會先自行結束；它的子行程失去父行程，`taskkill /T` 再也找不到這些子行程，於是殘留。

## 解決方法

kill 順序改成先終止行程樹、再關 stdin。測試 `Test_Backend_HandshakeFailure_TerminatesProcessTree`、`Test_Session_Close_AfterGrace_TerminatesProcessTree` 先紅後綠。go-rewrite c518bbf。

## 避免方法

- 已知限制：Windows 上 agent 自行優雅結束後才留下的孤兒子行程無法追蹤，需 Job Object。
- 假 agent 的等待不要用 `select{}`：Go 會偵測到全部 goroutine 阻塞而立即退出，測試會假綠。

## 相關檔案

- go-rewrite：`services/agent/acp/`（backend 的行程啟動與終止）