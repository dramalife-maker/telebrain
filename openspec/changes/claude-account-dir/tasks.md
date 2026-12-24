## 0. 先確認做法可行

- [x] 0.1 實測 `claude-agent-acp` 會把 `CLAUDE_CONFIG_DIR` 傳給 Claude Code：用一個暫存資料夾設定 Provider，確認 session 用的是那個資料夾（例如對話紀錄寫在 `<dir>/projects/` 下、或未登入時回報未登入），不使用擁有者的帳號資料夾內容。做不到就停下來回報 pm1，不要改做法。時限約 30 分鐘。

## 1. 資料與啟動

- [x] 1.1 migration 1798700000：`providers` 加 `config_dir TEXT NOT NULL DEFAULT '' CHECK (config_dir = '' OR kind = 'claude-code')`（用 `ensureColumns`，接在 1798600000 之後）；不加 unique index，不重複由 Go 端展開、`filepath.Clean` 後比對（Windows 用 `strings.EqualFold`）。dev:dba 已於 2026-12-23 審過規劃。repository 的 `assembleProvider`、`buildProviders` 與 upsert 要帶新欄位。驗證：migration 測試（舊庫升級、既有列為空、重跑不變、非 claude-code 填值被 CHECK 擋）。
- [x] 1.2 `ProviderConfig.ConfigDir`、儲存驗證（只有 claude-code、絕對路徑、`~` 展開、不可重複、環境變數不可有 `CLAUDE_CONFIG_DIR`）與 `Launch()` 加上 `CLAUDE_CONFIG_DIR`。驗證：「Claude Providers name their account folder」四個 Scenario。
- [x] 1.3 未登入不啟動。驗證：「A Claude Provider without a login does not start」，用暫存資料夾。

## 2. 帳號狀態與畫面

- [x] 2.1 帳號狀態 API：只回 state、email、plan，不回任何 token；測試用暫存資料夾與假檔案。驗證：已登入、看不到 email、還沒登入、API key 四種，以及回應不含 token。
- [x] 2.2 設定頁 claude-code 分頁的欄位、登入指令、狀態、重新檢查與改資料夾的確認（照 `docs/design/frontend.md` 共用元件總表，圖示按鈕）。驗證：test-views 三個 Scenario，1440 與 390。

## 3. 改資料夾後重開

- [x] 3.1 存檔偵測 `config_dir` 改變：結束用該 Provider 的主場與話題 session（主場先摘要），工作室 PM 下次從筆記重開；不停正在跑的 worker 與排程。驗證：「Changing an account folder starts its conversations again」。

## 5. 驗收後的修正（2026-12-24）

- [x] 5.1 帳號資料夾只接受本機磁碟路徑：先展開、Clean 再檢查，拒絕 UNC 與裝置路徑（`//server/share`、`/\server\share`、`\\server\share`、`\\?\`）；`Launch`、登入檢查與帳號狀態讀取都必須遵守檢查失敗（不啟動、不讀檔）。驗證：「Network folder is refused」與表格測試；變異：拿掉 UNC 檢查要轉紅。
- [x] 5.2 契約 harness 的隔離環境補上 `USERPROFILE`、`HOMEDRIVE`、`HOMEPATH`，不讓測試讀到這台電腦真實的家目錄。驗證：契約整輪；在 harness 測試斷言子程序的 `USERPROFILE` 在暫存目錄下。

## 6. 新增與刪除 Provider（2026-12-24 擁有者實測時發現畫面沒有新增按鈕）

- [x] 6.1 claude-code 分頁加「新增 Provider」與「刪除 Provider」圖示按鈕：新增時輸入名稱、取下一個未用的正整數 id，經既有儲存並套用流程存檔；預設 Provider（id 最小）不能刪；被 Agent 或工作室用到的不能刪（存檔也要擋），訊息列出 Agent 名稱與工作室 W- 編號；刪除前用共用確認框。後端已接受新 id 與移除列，若有缺再補。驗證：test-views 三個 Scenario（1440、390）、設定儲存的單元測試（新增一筆 claude-code、刪除未被引用的一筆、刪除被引用的一筆被拒），契約測試照跑。

## 4. 收尾

- [x] 4.1 `docs/subsystems/`、`CHANGELOG.md`。驗證：`make test`、`make linter`、`make linter-new`、test-views、契約整輪。
- [ ] 4.2 擁有者實測：新增「Claude（工作）」並在終端機登入，設定頁看到工作帳號 email；工作室改用它跑一件任務。
