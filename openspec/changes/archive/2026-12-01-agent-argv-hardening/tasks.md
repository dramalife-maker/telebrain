## 1. 實作

- [x] 1.1 落實 Requirement「Batch launchers refuse unsafe arguments」：在 `proc.ResolveCommand` 啟動路徑（或其唯一呼叫處的共用啟動函式）加總閘：執行檔是 `.cmd`／`.bat` 時逐一檢查參數，任一不符安全字元就回錯誤、不啟動。四個啟動處（codex 回合、ACP 回合、codex 握手、ACP 握手）都要經過。先盤點 telebrain 自己產生的參數（例如 `-c web_search="disabled"` 的引號、`-c mcp_servers.*` 的 URL 與 token、resume thread id）在 `.cmd` 下能否通過；能改寫成不含不安全字元的形式就改（例如 codex 接受不加引號的字串值），做不到就先回報 pm1，不可為了放行而放寬安全字元。驗證：單元測試涵蓋 `.cmd` 下含 `& | < > ^ " %` 與換行的參數被拒、正常參數放行、`.exe` 不受影響；用暫時的 `.cmd` 假執行檔確認 `model="x&echo>injected"` 不會產生檔案。
- [x] 1.2 落實 Requirement「Agent model and effort values are validated on input」：共用一個檢查函式；設定 API 存 agent、MCP `schedule_add`／`schedule_edit`／`followup_add` 都呼叫它，不合就回錯誤且不寫入。控制台排程表單顯示伺服器回的錯誤。驗證：單元測試涵蓋各入口的合法與不合法值；契約測試以 MCP 呼叫 `schedule_add` 帶 `x&calc` 被拒。
- [x] 1.3 落實 Requirement「Codex runs in the project directory without a path argument」：先用 codex-cli 0.166.0 確認沒有 `-C` 時以行程工作目錄為準（不符就先回報 pm1），再拿掉 `-C`。驗證：單元測試確認 argv 不含專案路徑、`command.Dir` 為專案路徑。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；有改前端時 `scripts/test-views.cjs` 通過；契約測試一輪全綠（`GOWORK=off`）。
