## 1. Schema：單一 table 取代兩張舊表

- [x] 1.1 在 `src/db/schema.sql` 依 single table keyed by chat_id with a kind column 的設計新增：`inbox_whitelist(chat_id INTEGER PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('dm','group')))`，並移除 `inbox_dm_whitelist`／`inbox_group_whitelist` 的 `CREATE TABLE IF NOT EXISTS` 定義。驗證：`sqlite_master` 查詢可見 `inbox_whitelist`，且 schema.sql 中不再出現舊表名稱。

## 2. 啟動時自動遷移舊表資料

- [x] 2.1 在 `src/db/store.rs` 實作 ad-hoc startup migration, not a schema-version framework，讓 legacy DM/group whitelist storage migrates automatically：連線初始化時偵測 `inbox_dm_whitelist` 或 `inbox_group_whitelist` 是否存在，若存在則把每列資料以對應 kind（`dm`/`group`）搬進 `inbox_whitelist`，成功後 `DROP TABLE` 兩張舊表。驗證：新測試以 temp DB 手動建立舊表並插入資料，開啟 store 後斷言 `inbox_whitelist` 含有兩表聯集資料、且 `sqlite_master` 中舊表已不存在。
- [x] 2.2 實作 conflicting legacy rows fail startup instead of being silently resolved：若同一 `chat_id` 同時出現在兩張舊表，遷移函式回傳含該 chat_id 的明確錯誤，且此次開啟失敗、兩張舊表維持不動（不執行 DROP）。驗證：新測試以 temp DB 讓同一 chat_id 同時存在於兩舊表，開啟 store 後斷言回傳錯誤訊息含該 chat_id，且事後兩舊表仍存在於 `sqlite_master`。

## 3. Legacy DM/group whitelist storage migrates automatically 的讀寫路徑改用單一表

- [x] 3.1 將 `fetch_inbox_whitelist(pool, table: &str)` 改為 `store.rs` read/write path keyed by `kind`：改成 `fetch_inbox_whitelist(pool, kind: &str)`，查詢 `SELECT chat_id FROM inbox_whitelist WHERE kind = ? ORDER BY chat_id`。驗證：既有測試 `inbox_digest_時刻與白名單往返` 不修改斷言內容、僅視需要調整 setup，仍需全部通過。
- [x] 3.2 將 `save()` 對兩張舊表各自的 delete-then-reinsert 改成對 `inbox_whitelist` 依 `kind` 篩選的 `DELETE FROM inbox_whitelist WHERE kind = ?` 加逐筆 insert（`dm` 與 `group` 各一次）。驗證：`inbox_digest_時刻與白名單往返` 測試中 `dm_whitelist`/`group_whitelist` 的存讀 round-trip 斷言維持通過。

## 4. 更新既有測試與 schema-presence 檢查

- [x] 4.1 將 `src/db/store.rs` 中檢查 `inbox_dm_whitelist`／`inbox_group_whitelist` 是否存在於 `sqlite_master` 的既有測試，改為檢查 `inbox_whitelist` 存在。驗證：該測試改動後執行通過，且不再引用任何舊表名稱字串。
