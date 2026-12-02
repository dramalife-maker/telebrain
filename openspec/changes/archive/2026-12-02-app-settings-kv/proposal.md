## Why

`app_settings` 是一列 30 多欄的寬表，混了設定值、機密（bot token、MCP token、API hash）與狀態旗標（user client 已設定、下一步清單已收起），還有殘留註解。設定頁存檔用 `OnConflict{UpdateAll}` 整列覆寫，每加一個狀態旗標都得避免被蓋掉。擁有者 2026-12-02 決定改成 key-value，機密與狀態旗標也放同一張表。dev:dba 已審查（2026-12-02）。

## What Changes

- `app_settings` 改為 `(key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`；`key` 必須小寫且非空，`value` 必須是合法 JSON。
- Key 沿用設定 API 的路徑名稱（例如 `chat.token`、`brain.agent`、`inbox.raw_retention_days`、`heartbeat.enabled`）；狀態旗標用 `state.` 前綴（`state.inbox_user_client_configured`、`state.onboarding_checklist_dismissed`）。
- Go 端新增設定 registry（`domain/settings`）：每個 key 的型別、預設值、驗證、是否機密、是否狀態。寫入不認識的 key 一律拒絕；讀到不認識的 key 忽略並記警告（避免降版起不來）；資料庫沒有該列時套預設值。
- 讀取：`Empty` 的定義改為「沒有任何非 `state.*` 的列」，與現行「有列＝已存過」等價；儲存值 JSON 壞掉或型別不符回 `Invalid`，原因只寫 key 名、不帶值。
- 寫入：設定頁存檔在一個交易內逐 key 差異寫入（只寫有變的 key；首次存檔全量寫入非 state key；nil／空白刪列），值一律參數綁定；設定頁存檔不會寫任何 `state.*`。user client 登入／停用改走專用寫入口寫 `state.inbox_user_client_configured`；`PUT /settings/api/config` 帶 `inbox.user_client_configured` 改為忽略（API 欄位保留）。
- 機密：遮罩與 `__KEEP__` 規則照舊；registry 的機密集合與 `Config.Masked()` 遮罩的欄位必須一致；任一機密 key 寫入值為 `__KEEP__` 都拒絕。
- 資料遷移：舊表改名、建 KV 表、逐欄複製（NULL、空白、空機密不存列；其他值即使等於預設也照存；狀態旗標為 1 才存 `true`）、比對筆數、刪舊表；已是 KV 時略過。遷移前照既有機制自動備份。舊的補欄位 migration 加守衛，避免對 KV 表加欄位。
- 事件：表名不變，同一交易一次 `settings` 事件；upsert 只在值改變時才算寫入。
- 清掉 `schema.sql` 殘留註解與 `database/models/settings.go` 過時的「shared with Rust」。

## Non-Goals

- providers 的 `env_json` 機密（留在 providers 表）。
- 讓 `state.*` 發獨立事件主題。
- 呼叫端改成只傳要改的 key（登入、advice 開關等仍 Load→改→Save，與現況相同）。

## Impact

- 影響規格：`settings-sqlite-store`（以及其他描述 app_settings 欄位的 requirement）。
- 影響程式：`domain/settings`（registry）、`database/models/settings.go`、`database/repository/settings.go`、`database/repository/onboarding.go`、`application/userclient/command/login.go`、`controllers/settings`、`cmd/rdbms/migrate`（新 migration、`schema.sql`、舊 migration 守衛、測試 fixture）、`contract-tests`（harness `EnableInbox*`、`remove_kiro_upgrade_test`）、文件。約 20–25 個檔案。
