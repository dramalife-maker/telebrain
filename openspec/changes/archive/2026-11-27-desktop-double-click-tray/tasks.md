## 1. 修正

- [x] 1.1 落實 MODIFIED Requirement「Tray mode activation」的預設模式：系統匣版不帶旗標時進入系統匣模式。建議做法是在 `main.go` 加一個 ldflags 可覆寫的預設值（例如 `defaultTray`），由 `Makefile` 的 `build-desktop` 注入；`make build` 不注入，維持前景模式。`--tray` 照樣接受。驗證：單元測試涵蓋「系統匣版無旗標 → tray」「主控台版無旗標 → 前景」「任一版帶 `--tray` → tray」。
- [x] 1.2 落實同一 Requirement 的資料庫預設：`cmd/server/startup.go` 的 `resolveStartup` 在系統匣模式沒有位置參數時，改用 exe 所在目錄的 `telebrain.db`（`os.Executable` 加 `filepath.EvalSymlinks`，來源可注入以便測試），移除 `%APPDATA%` 預設與「APPDATA 未設定」的錯誤；位置參數仍優先。exe 目錄不能寫入時（以實際建立暫存檔再刪除的方式判斷），用 `services/desktop` 既有的錯誤視窗顯示目錄與原因後結束。驗證：單元測試涵蓋「無參數 → exe 旁 telebrain.db」「位置參數優先」「目錄不可寫 → 回錯誤、不建立檔案」，全部用暫存目錄，不寫真實 `%APPDATA%\telebrain` 或 HKCU Run。
- [x] 1.3 文件：README、AGENTS.md 與本機 `.claude/skills/restart-telebrain/SKILL.md` 改寫啟動說明：系統匣版點兩下即可，預設資料在 exe 旁；正式環境仍可明確帶 `telebrain.db`。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3] `make build`、`make build-desktop`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以主控台版 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 重啟後，擁有者在 repo 根目錄點兩下 `telebrain-desktop.exe`（先結束正在執行的實例），出現系統匣圖示，開的是旁邊既有的 `telebrain.db`（資料都在）。
