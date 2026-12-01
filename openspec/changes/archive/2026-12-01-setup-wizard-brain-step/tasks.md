## 1. 後端

- [x] 1.1 落實 Requirement「Brain profile detection API」：用 `settingsdomain.ProfileDefaults` 取得各 profile 的預設指令，以 `exec.LookPath` 判斷是否已安裝（查找方式可注入）；inbox 支援與否沿用既有閘門宣告（kiro、codex 為 false），不可另外寫死一份。路由在設定模式和執行模式都要掛。驗證：單元測試涵蓋已安裝、未安裝、5 個 profile 齊全，以及 inbox 支援旗標。
- [x] 1.2 落實 Requirement「Brain handshake API」：ACP profile 跑 `initialize` 後立即關閉，codex 跑版本查詢；限時 20 秒，逾時要確實結束行程（含子行程），不開 session、不送 prompt。驗證：用 contract-tests 的假 agent 做決定性測試，涵蓋成功、指令不存在、初始化失敗、逾時（假 agent 不回應），並斷言沒有收到 prompt。

## 2. 前端

- [x] 2.1 落實 Requirement「Brain selection step」：在現有簡易設定的 bot token 步驟前插入「選大腦」步驟（精靈骨架另由 `setup-wizard-skeleton` 重整）。5 個選項、已安裝或未安裝標示、未安裝展開教學並提供重新檢查、選已安裝者自動握手、Kiro 和 Codex 的限制說明。存檔時 `brain.agent` 為所選 profile 對應的 agent，model 與 effort 為空。教學內容放在 `views/`，每份 3 到 5 步、附可複製指令與官方連結、不放截圖；各指令與登入方式必須依實作當下的官方文件確認，並在回報中列出來源連結。驗證：`scripts/test-views.cjs` 新增情境，涵蓋未安裝展開教學、握手失敗仍可下一步、Codex 顯示限制、存檔內容。

## 3. 契約測試

- [x] 3.1 契約測試新增：設定模式下 `GET /settings/api/setup/agents` 回 5 個 profile；以假 agent 呼叫 check 成功，且假 agent 沒收到 prompt。

## 4. 整體驗證

- [x] 4.1 [after: 1.1, 1.2, 2.1, 3.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試第一到十一批加新測試，以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者用一個空資料夾放新建的 `telebrain-desktop.exe` 點兩下，在「選大腦」步驟看到 5 個選項與正確的安裝狀態，選 Claude Code 握手成功。
