## 資料表（dev:dba 2026-12-02）

```sql
CREATE TABLE IF NOT EXISTS todo_connector_param_option_fetches (
    connector_id INTEGER NOT NULL REFERENCES todo_connectors(id) ON DELETE CASCADE,
    param_name   TEXT    NOT NULL,
    source_hash  TEXT    NOT NULL,
    attempted_at TEXT    NOT NULL CHECK (attempted_at GLOB '<instantFormat>'),
    fetched_at   TEXT    CHECK (fetched_at IS NULL OR fetched_at GLOB '<instantFormat>'),
    last_error   TEXT,
    PRIMARY KEY (connector_id, param_name)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS todo_connector_param_options (
    connector_id INTEGER NOT NULL,
    param_name   TEXT    NOT NULL,
    value        TEXT    NOT NULL CHECK (length(value) BETWEEN 1 AND 500),
    label        TEXT    NOT NULL CHECK (length(label) BETWEEN 1 AND 100),
    sort_order   INTEGER NOT NULL,
    PRIMARY KEY (connector_id, param_name, value),
    FOREIGN KEY (connector_id, param_name)
        REFERENCES todo_connector_param_option_fetches (connector_id, param_name) ON DELETE CASCADE
) WITHOUT ROWID;
```

`<instantFormat>` 用 `files` 套件的 `instantFormat` 常數（Taiwan 時間文字加 `+08:00`，同 `todo_sync_runs`）。

## 要點

- 抓取列一律 `INSERT ... ON CONFLICT DO UPDATE`；**不可**用 `INSERT OR REPLACE`（會先刪列，cascade 清光選項）。
- `source_hash` 是 `options_source` 正規化後的 hash；連接器存檔時 hash 改變就刪該參數的抓取列（cascade 清選項）。
- 連接器 `Replace` 包成交易，同交易內刪除「已不在 params 或已無 options_source」的參數抓取列。
- MCP 呼叫在交易外；交易只做「重算 hash 比對 → upsert 抓取列 → 刪舊選項 → 插新選項」。hash 不符（抓取期間連接器被改）就丟棄結果；連接器已被刪時 FK 錯誤視為已不存在，不算失敗。
- 失敗路徑另開短交易，只 upsert `attempted_at`、`last_error`，不動選項與 `fetched_at`。
- `mytodo_type_list` 與 API：先取需要的 connector id，再用一個 `IN` 查詢拉回選項與狀態（避免 N+1）。
- Migration：`rdbms make` 產生新 id，`DependsOn: {1796173624}`（或屆時最新），兩個 `CREATE TABLE IF NOT EXISTS`；不加進 `schema.sql`（初始 schema，加入後舊 migration 1795295196 重建 todo_connectors 會因被外鍵參照而失敗），新庫與舊庫都由此 migration 建表。
