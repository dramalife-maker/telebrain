## Why

Go 版的 `sessions` 表沿用 Rust 的設計，有四個缺口：`chat_id`／`thread_id` 存成文字但 Telegram 的 id 是整數；主聊天的 `thread_id` 為 NULL，SQLite 的主鍵不保證 NULL 唯一，同一個聊天可能有兩筆主聊天紀錄；`agent` 只是一段文字，agent 被移除後 session 指向不存在的 agent；`acp_session_id` 這個欄名只適用 ACP，之後 codex 的 thread id 也要存進同一欄。Go 已決定改以專案內的 `telebrain.db` 複本為基準獨立演進，現在是整理這張表的時機，並為後續的 agent 註冊表與 codex 後端（`go-agent-registry`、`go-codex-headless`）打底。

## What Changes

- 新增遷移，重建 `sessions`：加入 `id INTEGER PRIMARY KEY`；`chat_id`、`thread_id` 改為 INTEGER（`thread_id` 為 NULL 代表主聊天）；新增唯一索引 `(chat_id, ifnull(thread_id, 0))`；`acp_session_id` 改名為 `agent_session_id`；`agent` 改為可為 NULL 的外鍵，指向 `agents(name)`，`ON UPDATE CASCADE ON DELETE SET NULL`。
- 遷移保留既有資料：文字的 id 轉成整數，不能轉換的列回報錯誤並中止。
- `agents.profile` 加 CHECK，允許值為 `claude-code`、`cursor`、`codex`、`agy`、`kiro`。
- 儲存設定時 `agents` 由「整表全刪再重寫」改為差異更新：只新增、更新有變的 agent，只刪除被移除的 agent，使 `sessions` 的外鍵與摘要不被連帶清掉。
- 讀寫 session 的 Go 程式改用新欄位：`session.Record.ACPSessionID` 改名為 `AgentSessionID`，`Agent` 改為可為 NULL。
- 大腦開 session 時，紀錄的 `agent` 為 NULL 就使用預設 agent（設定的 `brain.agent`），並跳過 resume 直接開新 session，照常注入摘要與記憶。
- API 輸出不變：`GET /api/sessions` 仍以字串輸出 `chat_id`、`thread_id`，欄位名仍為 `acp_session_id`；契約測試不修改。

## Non-Goals

- 不整理 `memories`（其 `chat_id` 仍是文字）及其他資料表，待搬遷完成後再整理。
- 不整理 `agent_models`，歸後續的模型清單 change。
- 不更動 API 欄位名與前端。
- 不新增 agent 種類，那是 `go-agent-registry` 與 `go-codex-headless`。

## Capabilities

### New Capabilities

- `go-session-storage`: Go 版 session 與 agent 設定的儲存契約：欄位型別、主聊天唯一性、agent 外鍵與刪除行為、agent 為 NULL 時大腦的處理，以及設定儲存對 sessions 的保護。

### Modified Capabilities

(無。Rust 版的 session 規格描述 Rust 行為，維持不變。)

## Impact

- 資料庫與遷移：`cmd/rdbms/migrate/files/`（新增遷移與測試）、`cmd/rdbms/migrate/version.go`
- 模型與儲存庫：`database/models/`、`database/repository/session.go`、`database/repository/settings.go`
- 領域與應用層：`domain/session/`、`application/session/`
- 大腦流程：`services/brain/brain.go`、`services/conversation/`
- API：`controllers/session/`（輸出轉換，格式不變）
- 契約測試：不修改，需維持全綠
- 資料：根目錄 `telebrain.db`（遷移於首次啟動或手動 migrate 時套用）
