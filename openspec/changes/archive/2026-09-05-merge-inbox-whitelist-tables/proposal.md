## Why

Inbox whitelist 目前用兩張獨立的 SQLite table（`inbox_dm_whitelist`、`inbox_group_whitelist`）儲存，兩者結構完全相同（`chat_id INTEGER PRIMARY KEY`），只靠 table 名稱區分 DM 與群組。這是不必要的 schema 重複，合併成單一 table 可以減少 schema 維護面。

## What Changes

- 新增 `inbox_whitelist(chat_id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('dm','group')))` 取代 `inbox_dm_whitelist` 與 `inbox_group_whitelist`。
- 應用程式啟動連線 DB 時，若偵測到舊表 `inbox_dm_whitelist` 或 `inbox_group_whitelist` 存在，將資料搬移到新表後 `DROP` 舊表。
- 若遷移時發現同一個 `chat_id` 同時存在於兩張舊表中，視為資料不一致，遷移失敗並回傳明確錯誤，不自動覆蓋或選邊。
- `src/db/store.rs` 的 whitelist 讀寫邏輯改為對單一 table 以 `kind` 欄位篩選查詢與寫入。
- `src/db/schema.sql` 移除兩張舊表定義，改為單一 `inbox_whitelist` 定義。
- **不變**：`InboxConfig.dm_whitelist` / `InboxConfig.group_whitelist` 兩個欄位、`src/inbox/whitelist.rs` 的 `is_whitelisted()` 介面、Settings UI 的兩個獨立輸入框，這些對外行為完全不受影響，此變更純粹是儲存層內部重構。

## Non-Goals

- 不合併 Rust 層 API（`InboxConfig` 仍保留 `dm_whitelist`／`group_whitelist` 兩個獨立欄位），也不合併 Settings UI 的兩個輸入框。這些屬於使用者可見的概念分類，沒有理由跟著 DB table 合併。
- 不引入版本化 migration 框架；沿用專案現有「啟動時偵測欄位/表是否存在、缺就補」的 ad-hoc 遷移慣例（見 `src/db/store.rs` 既有的 `has_column` / `ALTER TABLE` 遷移函式）。
- 不處理舊表資料衝突的自動修復（例如同一 chat_id 出現在兩張舊表）——這種情況視為髒資料，遷移直接失敗，交由人工排除。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `settings-sqlite-store`: adds a requirement that legacy DM/group whitelist storage auto-migrates on startup, preserving existing entries, and that conflicting legacy data fails startup with an explicit error instead of silently picking a winner.

## Impact

- Affected specs: `settings-sqlite-store` (added requirement for whitelist storage migration; existing round-trip and schema-presence requirements are unchanged since `InboxConfig` fields, `is_whitelisted()` behavior, and the settings UI contract stay the same).
- Affected code:
  - Modified:
    - src/db/schema.sql
    - src/db/store.rs
