## Context

- 開關：`features.advice_send`（domain/settings/registry.go:490、config.go:231-232），預設 false；`AdviceSendFeature`（application/inbox/query/advice_send_feature.go）與 `AdviceSendSwitch`（domain/inbox/advice_outbound.go:59）每次讀；關閉時送出回 `ErrAdviceSendDisabled` → 403 `建議一鍵代發未開啟`（controllers/inbox/advice_send.go）。
- 前端依開關顯示按鈕（views/js/inbox/send.js、views/js/shared/advice-send.js、views/mini/send.js），設定頁實驗區有開關（views/index.html、views/js/settings/form.js）。
- 儲存設定：`HasAdviceSend` 保留原值邏輯（application/settings/command/save_config.go:92-93）。
- 載入未知 key：database/repository/settings.go:106-110 每個 process 每個 key 警告一次，其餘忽略。

## Decisions

- 移除開關的所有程式路徑：registry 項目、Config 欄位、DTO 欄位與 `HasAdviceSend`、`AdviceSendFeature`／`AdviceSendSwitch` 與 `ErrAdviceSendDisabled`（或改為永遠開啟後刪除，以實作者選最少改動但不留死碼為準）。
- 控制台、Mini App 的按鈕顯示只看既有的其他條件（有草稿／有問題、建議狀態、user client 是否設定等），不再看開關；設定頁實驗區移除該開關與說明。
- 設定 API 回傳不再包含 `features.advice_send`；舊的前端或請求帶了這個欄位時忽略，不報錯。
- migration（dev:dba 2026-12-10 審查）：新的 `Migrate<ts>`（ts 大於目前最新），`Up` 在 `db.Transaction` 內執行 `DELETE FROM app_settings WHERE key = 'features.advice_send';`，刪 0 列不算錯，可重跑；不搬移值。回滾靠自動備份。migration 測試：插入 `features.advice_send` 與 `features.todo_sync` 兩列，`Up` 跑兩次，只剩 todo_sync、第二次不出錯。
- 原本關閉開關的使用者，升級後按鈕會出現（擁有者決定的行為改變）。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - 送出 API 在沒有任何開關設定時可送出（沿用既有送出測試，移除 403 情境）。
  - 設定 API 回傳與儲存不含 `features.advice_send`；帶了也被忽略。
  - test-views／test-mini：有草稿的建議顯示「送出」，有問題的顯示「代問」，不需開關；設定頁實驗區沒有一鍵代發開關。
  - migration 測試如上（暫存 DB）。
  - 契約測試（`GOWORK=off`），contract-tests/inbox_advice_send_test.go 移除開關相關情境。