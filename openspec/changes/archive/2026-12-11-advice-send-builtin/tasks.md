## 1. 實作

- [x] 1.1 移除 `features.advice_send` 的後端路徑（設定、DTO、開關查詢、403 路徑），落實「Advice sending is always available」的 API 部分（design「Decisions」）。驗證：送出 API 無開關可送、設定 API 不回傳不儲存該欄位的測試。
- [x] 1.2 刪除 app_settings 殘留列的 migration（design「Decisions」migration，已過 dev:dba）。驗證：情境「Stale setting row is removed」的暫存 DB migration 測試。
- [x] 1.3 [after: 1.1] 控制台與 Mini App 移除開關判斷與設定頁開關。驗證：情境「Buttons shown without any switch」「No switch in settings」的 test-views／test-mini 斷言。

## 2. 整體驗證

- [x] 2.1 [after: 1.2, 1.3] 契約測試（`GOWORK=off`）全綠；`make build`、`make test`、`make linter`、`node scripts/test-views.cjs`、`node scripts/test-mini.cjs` 通過；`CHANGELOG.md` Changed 一句白話（建議一鍵代發改為內建功能，設定頁不再有開關）；AGENTS.md 與 docs/design/frontend.md 移除開關描述。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在設定頁看不到一鍵代發開關，建議頁仍可正常送出與代問。