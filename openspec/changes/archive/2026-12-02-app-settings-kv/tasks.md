## 1. Registry 與讀寫（dev:dba 2026-12-02 審查過）

- [x] 1.1 `domain/settings/registry.go`：28 個 key（對照表見本 change 的 `design.md`）的型別、預設、驗證（port 1..65535、天數 ≥0、間隔 ≥1、`heartbeat.active_hours` 格式、briefing 長度上限）、secret／state 旗標。數字解碼用 `json.Number` 拒絕小數與指數；布林只收 `true`／`false`；寫入用型別化 `json.Marshal` 的正規字串。驗證：表驅動測試涵蓋未知 key、型別錯、邊界值、任一機密 key 寫入 `__KEEP__` 被拒；registry 機密集合與 `Config.Masked()` 一致性測試。
- [x] 1.2 [after: 1.1] KV 讀取：`database/models/settings.go` 改 `{Key, Value, UpdatedAt}`（刪 `AppSetting` 與子 struct、過時註解）；`loadSettings` 讀 KV 套預設；Empty ⇔ 無非 `state.*` 列；壞 JSON／型別錯 → Invalid（只寫 key 名）；未知 key 忽略並 `slog.Warn`。驗證：Empty、Invalid、未知 key、缺列套預設。
- [x] 1.3 [after: 1.2] KV 寫入：`Save` 在 `db.Transaction` 內讀舊值做差異 upsert（`INSERT … ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at WHERE value != excluded.value`），nil／空白刪列，首次（Empty）全量寫非 state key，忽略所有 `state.*` 與 `Config.Inbox.UserClientConfigured`；只用 `Exec` 綁定參數，不用 GORM `Save`／`Updates` struct 或 map。驗證：只寫有變 key、`updated_at` 只在變動時更新、`Save` 不動 `state.*`、一次存檔一次 `settings` 事件、相同值存檔不發事件。
- [x] 1.4 [after: 1.3] 狀態寫入口：新 port（不加進 `settings.Repository`，例如 `SaveUserClient(ctx, apiID, hash, configured)`）；`application/userclient/command/login.go` 登入與停用改用它；`database/repository/onboarding.go` 的 `Dismissed`／`Dismiss` 改讀寫 `state.onboarding_checklist_dismissed`（Empty 時回 `ErrNoSettings` 不建列；已是 true 不寫入）。`controllers/settings` 測試與 CHANGELOG 註明 PUT 帶 `inbox.user_client_configured` 改為忽略。驗證：`onboarding_test.go` 情境全綠；登入後旗標為 true；設定頁存檔後旗標不變。

## 2. 資料遷移

- [x] 2.1 [after: 1.2] 新 migration（`rdbms make`，`DependsOn: {1796132200}`）：已無 `id` 欄就 return；rename → 建 KV（含 `CHECK (key = lower(key) AND length(key) > 0)`、`CHECK (json_valid(value))`）→ `INSERT … SELECT … UNION ALL` 逐欄複製（字串 `json_quote`、整數 `CAST AS TEXT`、布林 `CASE`、`inbox_digest_times_json` 需 `json_valid` 且為陣列才複製）→ 比對筆數不符就報錯 → drop legacy。`updated_at` 用 `strftime('%Y-%m-%d %H:%M:%S','now','+8 hours') || '+08:00'`。`schema.sql` 改 KV 並刪殘留註解。`1795181509`、`1796132200` 加守衛（app_settings 有 `key` 欄就略過）。抽出測試 helper 建舊寬表，改寫用舊欄位的 6 個 migrate 測試。驗證：新庫欄位恰為 key/value/updated_at；升級逐 key 比對（含 NULL、空字串、壞 digest_times 各一組）；重跑冪等；空舊表維持 Empty。

## 3. 契約測試與文件

- [x] 3.1 [after: 1.4, 2.1] `contract-tests/harness`：`EnableInbox*` 等原本靠 PUT 設 `user_client_configured` 的地方改用 `ExecSQL` 寫 `state.inbox_user_client_configured`；`remove_kiro_upgrade_test` 先還原舊寬表再重跑。`contract-tests/README.md`、`docs/design/architecture.md`、`docs/design/go-structure.md`、`AGENTS.md`、CHANGELOG 同步。
- [x] 3.2 盤點 `openspec/specs/` 裡描述 `app_settings` 欄位的 requirement（例如本 capability 的 briefing、operator_salutation、heartbeat、inbox secretary 等），在本 change 加 MODIFIED delta 改成 key 描述；寫前先 grep 確認 requirement 所在 capability。驗證：`spectra validate app-settings-kv`。

## 4. 整體驗證

- [x] 4.1 [after: 3.1, 3.2] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試一輪全綠（`GOWORK=off`）。
- [x] 4.2 [after: 4.1] pm2 重啟正式環境：確認遷移前備份檔已建立、`/api/status` 為 running、設定頁讀得到原本的值（token 仍遮罩）、總覽清單收起狀態保留。不可直接讀 telebrain.db。
