## 1. Status API 欄位

- [x] 1.1 寫失敗測試：`GET /api/status` 在 running／setup 皆含 `version == env!("CARGO_PKG_VERSION")` 與非負 `uptime_seconds`（對應設計「version 用 CARGO_PKG_VERSION」「uptime 用 SettingsState 的 Instant」與需求 Coarse runtime status）。驗證：測試失敗，因欄位尚不存在
- [x] 1.2 `SettingsState` 帶 `started_at`，`get_status` 回傳 `version` 與 `uptime_seconds`。驗證：1.1 通過

## 2. 狀態頁版面

- [x] 2.1 狀態頁顯示版本、可讀已運行時間、模式；設定模式另顯示標了「原因」的 reason；不顯示設定檔路徑、不畫子系統燈（對應設計「狀態頁版面：定義列，不做儀表板」）。驗證：`PAGE_HTML` 測試含版本／已運行／原因標籤；手動開狀態頁對照版本並見 uptime 增加

