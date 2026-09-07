<!--
Each task: behavior/contract + verification. File paths are locators only.
tdd: true — 先寫失敗測試再實作。
-->

## 1. Store 去重 API 與索引

- [x] 1.1 依 Decision「去重鍵為 `(thread_id, message_id)`，範圍為單一 chat JSONL」與 Requirement「Per-chat JSONL append is idempotent on message identity」：先寫失敗測試涵蓋 Retransmitted message is not written twice、Different message ids still append、Same message id in different threads appends separately；驗證：測試先紅後綠
- [x] 1.2 依 Decision「索引：程序內 per-chat `HashSet`，懶載入自 JSONL」與「策略：已存在則略過（保留首次列）」：實作懶載入索引與略過寫入，熱路徑在索引已載入後不每次全檔掃描；驗證：1.1 場景轉綠，並有測試或註解／斷言證明第二次 append 不依賴全檔線性搜尋作為唯一閘門（例如透過 index 命中）
- [x] 1.3 依 Scenario「Restart still respects identities already on disk」：新 index 實例（模擬重啟）對磁碟既有 id 再 append 仍略過；驗證：對應單元測試通過

## 2. 收訊接線與觀測

- [x] 2.1 依 Decision「回傳語意讓呼叫端可觀測」：寫入 API 區分新寫／略過／錯誤；`try_append_observed` 在略過時不視為 IO 失敗、不刷 warn；驗證：單元測試對略過回傳與「新寫入 true」可區分，或 receive 路徑測試確認重送不增加行數
- [x] 2.2 回歸：既有 capture／whitelist／mention 閘門與 prune／find_record 行為不變；驗證：`cargo test --lib inbox::` 與相關 `telegram_user::receive` 測試通過
