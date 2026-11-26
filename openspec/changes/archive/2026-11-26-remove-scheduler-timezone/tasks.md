## 1. 後端

- [x] 1.1 落實 Requirement「Time zone is fixed to Taiwan time」的設定部分：`domain/settings.SchedulerConfig` 移除 `Timezone`（嚴格解碼的已知欄位清單同步，收到 `timezone` 依既有未知欄位規則拒絕）；`database/models`、`database/repository/settings.go` 移除對應欄位；新增版本化 migration，`Up` 為 `dropColumnIfExists(db, "app_settings", "scheduler_timezone")`（DBA 已審：modernc SQLite 3.41 支援 DROP COLUMN，沒有索引、觸發器、檢視、CHECK、FK 引用此欄，可在 migration 交易內執行，不需 rebuild），在 `version.go` 註冊並 `DependsOn: []int64{1795352965}`；同一份變更刪除 `schema.sql` 的 `scheduler_timezone` 行；`domain/settings/testdata/first_run_config.json`、`config_test.go` 已知欄位清單、`services/mcp/server.go` 中提到設定時區的描述文字一併更新。停止讀寫此欄的程式必須與 migration 同一份 commit。驗證：migration 測試（暫存資料庫）涵蓋「舊庫有欄位且其他設定為非預設值 → 欄位消失、其他值不變、`PRAGMA foreign_key_check` 乾淨」「重跑為 no-op」「由新 `schema.sql` 建的新庫沒有此欄且 migration 正常」；設定解碼測試涵蓋「含 `scheduler.timezone` 被拒」。
- [x] 1.2 落實同一 Requirement 的計算部分：所有讀 `Scheduler.Timezone`／`schedule.Settings.Timezone`／`TimezoneSource` 的程式改用專案既有的固定台灣時間（沿用現有的 taipei location，不新增第二份）；移除只為時區設定無效存在的分支與型別（心跳 `TimezoneInvalid` 與 testticks 對應狀態、「認不得的時區」錯誤、`todosyncquery.SchedulerTimezone` 與其 Wire 綁定），`make wire` 重生；MCP `datetime_now` 回台灣時間。驗證：既有單元測試改為不注入時區仍通過；新增「排程 `0 9 * * *` 在 2026-11-25 10:00 台灣時間的下次執行為 2026-11-26 09:00+08:00」；`grep -rn "Timezone" --include=*.go` 只剩與設定無關的用法（例如 `datetime_convert` 的參數）。

## 2. 前端

- [x] 2.1 落實同一 Requirement 的設定頁部分：`views/index.html` 移除「時區」欄位，提示文字的「時區同 scheduler.timezone」改為「台灣時間」；`views/js/settings/form.js`、`readfirst.js` 移除欄位讀寫與摘要中的時區；`views/js/schedule/list.js`、`inbox/list.js`、`inbox/thread.js`、`shell/status.js`、`planning/*` 讀時區的地方改用固定 `Asia/Taipei`（集中成一個常數）。驗證：`scripts/test-views.cjs` 通過；設定頁存檔送出的 JSON 不含 `timezone`。

## 3. 文件與契約測試

- [x] 3.1 `contract-tests/harness` 的 `SetSchedulerConfig` 不再寫 `timezone`（改名或調整參數），相關 harness 測試與註解更新；README、AGENTS.md 移除 `scheduler.timezone` 的說明，改寫為固定台灣時間。驗證：`grep -rn "scheduler.timezone\|scheduler_timezone"` 在 `openspec/` 以外沒有殘留（migration 本身除外）。

## 4. 整體驗證

- [x] 4.1 [after: 1.1, 1.2, 2.1, 3.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）；以真實資料庫的本機暫存副本跑一次 migration，確認欄位移除且其他設定不變，用完刪除副本。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 重啟後，擁有者在設定頁「系統」分頁看不到時區欄位，存檔正常，排程與收件匣顯示的時間仍是台灣時間。
