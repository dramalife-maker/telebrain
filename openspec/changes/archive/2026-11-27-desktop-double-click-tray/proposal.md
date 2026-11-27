## Why

`telebrain-desktop.exe` 以 `-H windowsgui` 建置，不帶 `--tray` 啟動時會進入前景模式。前景模式沒有主控台視窗、沒有系統匣圖示，log 也寫到看不見的 stdout，所以一般使用者點兩下後，程式會在背景執行，看不到也關不掉。另外系統匣模式在沒有指定資料庫路徑時用 `%APPDATA%\telebrain\telebrain.db`；開機自動啟動寫入的是 `"<exe>" --tray`，沒有帶路徑，所以會開到另一份資料庫，跟擁有者現在用的 exe 旁 `telebrain.db` 不同。

擁有者決定：系統匣版點兩下就進系統匣模式，資料預設放在 exe 同目錄。

## What Changes

- `make build-desktop` 產生的系統匣版不帶任何旗標時，預設進入系統匣模式，例如以 ldflags 注入預設值。`--tray` 照樣接受。主控台版 `telebrain.exe`（`make build`）維持前景模式。
- 系統匣模式沒有指定資料庫路徑時，用 exe 所在目錄的 `telebrain.db`（以 `os.Executable` 解析並跟隨符號連結），不再用 `%APPDATA%\telebrain\`。位置參數指定的路徑仍然優先。
- exe 所在目錄不能寫入時，系統匣模式跳出錯誤視窗說明原因與路徑，然後結束，不改用其他位置。
- 開機自動啟動的登錄值不變（`"<exe>" --tray`），依新的預設自然開到 exe 旁的資料庫。

## Impact

- 影響規格：`go-desktop-shell`。
- 影響程式：`cmd/server/startup.go`、`cmd/server/cmd.go`、`main.go`（旗標預設）、`Makefile`（build-desktop 的 ldflags）、`services/desktop`（錯誤視窗）、`.claude/skills/restart-telebrain` 與 README、AGENTS.md 的啟動說明。
- 不改資料庫結構。
