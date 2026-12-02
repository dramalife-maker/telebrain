## 欄位 → key 對照（dev:dba 2026-12-02）

nullable 欄位的預設是「不存列」（讀成 null）。

| 舊欄位 | key | 型別／預設 | 旗標、驗證 |
|---|---|---|---|
| chat_token | `chat.token` | string / `""` | secret |
| chat_group_id | `chat.group_id` | int / 0 | |
| chat_admin_id | `chat.admin_id` | int / 0 | |
| chat_home_thread_id | `chat.home_thread_id` | int\|null | |
| mcp_host | `mcp.host` | string / `"127.0.0.1"` | |
| mcp_port | `mcp.port` | int / 8765 | 1..65535 |
| mcp_token | `mcp.token` | string / `""` | secret |
| brain_agent | `brain.agent` | string / `"claude-code"` | |
| brain_model | `brain.model` | string\|null | |
| brain_effort | `brain.effort` | string\|null | |
| brain_briefing | `brain.briefing` | string\|null | 長度上限（例如 64 KiB） |
| operator_salutation | `brain.operator_salutation` | string\|null | |
| brain_session_reset_after_hours | `brain.session_reset_after_hours` | int / 6 | ≥1 |
| brain_doc_download_retention_hours | `brain.doc_download_retention_hours` | int / 168 | |
| scheduler_poll_interval_seconds | `scheduler.poll_interval_seconds` | int / 30 | ≥1 |
| scheduler_max_lateness_minutes | `scheduler.max_lateness_minutes` | int / 30 | ≥1 |
| inbox_digest_times_json | `inbox.digest_times` | array / `["12:30","20:00"]` | 直接存陣列 |
| inbox_raw_retention_days | `inbox.raw_retention_days` | int / 30 | ≥0 |
| inbox_summary_retention_days | `inbox.summary_retention_days` | int / 60 | ≥0 |
| inbox_processed_retention_days | `inbox.processed_retention_days` | int / 7 | ≥0 |
| heartbeat_enabled | `heartbeat.enabled` | bool / false | |
| heartbeat_interval_minutes | `heartbeat.interval_minutes` | int / 30 | ≥1 |
| heartbeat_active_hours | `heartbeat.active_hours` | string\|null | `HH:MM-HH:MM` |
| inbox_user_client_api_id | `inbox.user_client_api_id` | int\|null | 正 int32；設定頁可編輯，由 `Save` 寫 |
| inbox_user_client_api_hash | `inbox.user_client_api_hash` | string / `""` | secret；設定頁可編輯 |
| inbox_advice_enabled | `inbox.advice_enabled` | bool / false | |
| inbox_user_client_configured | `state.inbox_user_client_configured` | bool / false | state |
| onboarding_checklist_dismissed | `state.onboarding_checklist_dismissed` | bool / false | state |

- `id` 不遷移；`Chat.Platform` 是常數不存。
- 若某個 key 名與設定 API 回應的路徑不同（例如 API 是 `brain.operator_salutation` 但 JSON 欄位名不同），registry 另存 `APIPath`，`FieldError.Field` 與契約測試斷言維持現狀。

## 決策

- Key 沿用 API 路徑名，不另取 `telegram.*`：只有一套命名。
- 讀到未知 key 忽略並警告（降版不致起不來）；寫入未知 key 拒絕。
- Empty ⇔ 無非 `state.*` 列（等價於現行「有列＝已存過」；`Dismiss` 在 Empty 時回 `ErrNoSettings`）。
- 非 NULL 值即使等於預設也照存：之後改預設值不會悄悄改變既有使用者的設定。
- 事件：表名不變，`observe.go` 依 SQL 抓表名、同交易同表只通知一次；upsert 帶 `WHERE value != excluded.value` 避免相同值也發事件。
