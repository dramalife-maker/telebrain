## 1. 確認 CLI 輸出（限時約 30 分鐘）

- [x] 1.1 用本機已安裝的 CLI 確認三個指令與輸出格式，記在回報裡：codex `codex debug models`（JSON；確認要取哪些欄位當 id／label、是否要排除隱藏或不可用的模型；只列清單、不送訊息）、cursor 的 agent CLI 列模型指令（例如 `agent --list-models` 或 `agent models`，確認實際旗標與格式）、agy `agy models`（tab 分隔 id 與 label）。不得修改使用者的 CLI 設定或登入狀態。任一指令不存在或格式無法判斷，先回報 pm1 再繼續其他兩個。

## 2. 實作

- [x] 2.1 [after: 1.1] 落實 Requirement「CLI-backed profiles refresh their model lists from the CLI」：各 profile 加模型清單讀取（解析器為純函式、可單元測試）；啟動用該 profile 預設 Provider 的指令與環境變數，走既有啟動路徑（含 `.cmd` 參數安全檢查）、設逾時、只讀 stdout；`ListModels` 在 `refresh` 或快取為空時刷新，成功 upsert-and-prune `source = cli` 列，失敗保留快取並回白話 notice（不含 token、env 值、完整指令列）；同一 profile 同時只跑一次（例如 singleflight）。移除 `CLIRefreshUnavailable`。驗證：解析器單元測試（三種格式、空輸出、壞輸出）；刷新成功保留 `enabled`、新增預設啟用、刪除消失的 id；失敗保留快取與 enabled；逾時；並發只啟動一次；契約測試用假 codex 執行檔驗證 `refresh=1` 回傳 cli 模型、假 CLI 失敗時 notice 非空且快取不變。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；有前端改動時 test-views 通過；`make contract-test` 全綠。
- [x] 3.2 [after: 3.1] pm2 上線後在設定頁對 codex（本機已安裝）按「刷新目錄」，確認列出模型且沒有錯誤訊息。
