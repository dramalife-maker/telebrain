## 1. 資料庫

- [x] 1.1 落實 Requirement「Migration removes Kiro data and repoints its references」（dev:dba 2026-12-01 審查過）：
  - 新 migration `DependsOn: 1795850875`，單一 transaction；順序：選替代 Agent → 改指並清 model／effort、寫 `audit_log` → 刪 Kiro sessions → 刪 `agent_models` → 刪 Kiro agents →（需要時）建替代 Agent／Provider → 刪 Kiro providers → 重建 `providers`。
  - 重建：`rebuildTable` 拒絕被參照的表、transaction 內不能關 `foreign_keys`，照 `1795850875 moveLaunchSettings` 的五步模式（sessions 去 FK → agents 去 FK → providers 新 CHECK → agents 回 FK → sessions 回 FK），重用其常數，`after` 重建 `idx_sessions_conversation`、`idx_agents_provider_id`；`sqlite_master` 的 providers 已不含 `'kiro'` 就略過。
  - `audit_log.created_at` 用 `strftime('%Y-%m-%d %H:%M:%S','now','+8 hours') || '+08:00'`；content 不含 token、env。
  - `schema.sql` 只改 providers 的 CHECK 與刪掉 `(4,'kiro','Kiro')` 種子，不動 sessions／agents 區塊。
  - 完成時在 log 寫一行改指與刪除的筆數。
  
  驗證（只用暫存資料庫）：規格三個情境；新庫（新版 schema.sql＋全部 migration）沒有 Kiro 且插入 kind `kiro` 被拒；舊庫含非預設 id 的 Kiro Provider（例如 `Kiro (2)`）與多個 Kiro Agent，重建後 `sqlite_sequence` 與索引都在；非 Kiro 的 sessions 不變；`claude-code` 名稱被 Kiro Agent 占用、沒有 claude-code Provider 兩個邊界；`foreign_key_check` 通過；重跑不出錯。

## 2. 程式

- [x] 2.1 [after: 1.1] 落實 Requirement「Kiro is not a supported profile」：移除 `acp.KiroProfile`、registry 登記、`settings.ProfileKiro` 與預設指令、`modelcatalog.KnownProfiles` 與 Kiro 種子、閘門裡 Kiro 專屬的工具標題與空 kind 特例（確認其他 profile 不依賴後再拿掉）、1.4 白話拒絕訊息與其他錯誤訊息裡提到 Kiro 的文字。相關單元測試改用其他 profile 或刪除。驗證：`grep -ri kiro` 在 Go 程式（不含 migration 歷史檔）只剩新 migration 與其測試；單元測試涵蓋存 kind `kiro` 的 Provider 被拒。
- [x] 2.2 [after: 2.1] 前端：設定精靈與 AI Provider 分頁拿掉 Kiro（`views/index.html`、`brain-guides.js`、`readfirst.js` 等）；`scripts/test-views.cjs` 裡用到 Kiro 的情境改用其他 profile 或刪除，保持原本要驗的行為。驗證：test-views 全過，且有情境確認精靈與 AI Provider 區沒有 Kiro。
- [x] 2.3 [after: 2.1] 契約測試：刪除 `contract-tests/kiro_brain_test.go`；batch11 與 harness 裡的 Kiro 用法改用其他 profile；新增一個契約測試：舊資料庫含 Kiro Provider、Agent 與指到它的 `brain_agent`，啟動後改指 `claude-code`。

## 3. 文件與規格

- [x] 3.1 README、AGENTS.md、CHANGELOG、`contract-tests/README.md`、`docs/design/architecture.md` 拿掉 Kiro 的支援說明（CHANGELOG 記一筆移除）。
- [x] 3.2 盤點 `openspec/specs/` 裡把 Kiro 列為支援項目的 requirement（例如 `acp-agent-profiles`、`profile-model-catalog`、`settings-web-ui`、`go-inbox-advice-thread`、`async-mcp-followup`），在本 change 加 MODIFIED delta 拿掉 Kiro；只是歷史敘述的不改。`kiro-acp-worker` 移除後若整份為空，依 Spectra 規則處理（回報 pm1）。驗證：`spectra validate remove-kiro` 通過。

## 4. 整體驗證

- [x] 4.1 [after: 1.1, 2.1, 2.2, 2.3, 3.1, 3.2] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；test-views 通過；契約測試一輪全綠（`GOWORK=off`）。

## 5. 上線

（pm2 封存注意：Spectra 不刪空規格，封存後刪掉 `openspec/specs/kiro-acp-worker/` 整個資料夾，再跑 `spectra validate --specs`；2026-12-01 pm1 決定。）


- [x] 5.1 [after: 4.1] pm2 重啟正式環境後，從每日 log 看 migration 記下的改指筆數（migration 需在 log 寫一行「改指 N 筆、刪除 Provider M 筆」，不含其他內容；不可直接讀 telebrain.db）並回報；確認 `/api/status` 為 running。
