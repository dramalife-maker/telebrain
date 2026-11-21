## Why

`contract-tests-batch7` 對 Go 版的 `Test_TodoConnectors_APIAndParams`、`Test_TodoSync_RunPushAndHold` 失敗：Go 版沒有 connector API（`POST /api/todo-connectors` 404）、參數工具與同步引擎。待辦同步把本地待辦推到外部系統（經外部 MCP 伺服器），是工作待辦的主要出口。

## What Changes

- connector：儲存、驗證（名稱、URL、JSON 範本、未知佔位符、`update_tool`／`update_args` 成對）、參數定義、URL 改變時清除 token、路由設定（類型與預設 connector），HTTP API 比照 Rust 版 `src/settings/handlers.rs`。
- 參數：佔位符解析、缺必要參數時暫停推送、類型的 AI 指示、大腦的參數 MCP 工具，比照 Rust 版 `src/mcp/tools.rs`。
- 同步引擎：建立與更新推送、外部 id 擷取、`args_hash` 比對、排程與手動觸發、同步狀態，比照 Rust 版 `src/todo_sync/engine.rs`。
- DBA 第二次審查的實作建議：
  - 推送結果寫回以短交易執行，先停用其他 active 連結再 upsert；更新時以 `external_id` 做條件式寫回。
  - 外部 HTTP 呼叫不可放在交易內。
  - 同一行程內只允許一輪同步（`atomic.Bool`），手動觸發遇到進行中回 409。
  - 寫連結遇到外鍵錯誤（待辦或 connector 在呼叫期間被刪）只記警告，不中止整輪。
  - 待推送查詢以一個 JOIN 在 SQL 端排除不需處理的列。
  - API 不回傳 token，只回傳是否已設定；寫入 `last_error` 前去除機密。
  - 更新 connector 時未帶 token 要保留舊值。

## Non-Goals

- AI 建議 connector 設定、設定頁與控制台的參數編輯 UI（契約測試未涵蓋）。
- token 加密存放（個人本機使用，維持明文，DB 檔不進版控）。

## Capabilities

### New Capabilities

- `go-todo-sync`：Go 版待辦 connector、參數與同步需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-todo-sync（新）
- Affected code（go-rewrite 分支）:
  - New: domain／application／controllers 的 connector 與 sync、services/todosync（同步引擎與背景任務）、外部 MCP 用戶端、MCP 參數工具與測試
  - Modified: database/repository/、routers/、cmd/server/（背景任務生命週期）、cmd/server/wire.go
  - Removed: none
