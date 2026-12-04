## 1. 規格對齊

- [x] 1.1 主規格 `inbox-console`「Inbox list」對齊兩行摘要時間；實作已在 `settings-search-digest-lines`（commit c7f1c57a），其 `scripts/test-views.cjs` 情境「inbox digest times are two lines」涵蓋「Digest times on two lines」「Only the next digest time」。驗證：agent 內容審查 delta 與實作一致、`spectra validate` 通過。

## 2. 擁有者驗收

- [x] 2.1 [after: 1.1] 與 `settings-search-digest-lines` 2.1 同一次目視：收件匣摘要時間分兩行。（擁有者已驗收 2026-12-04）

