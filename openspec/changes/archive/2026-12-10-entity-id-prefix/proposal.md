## Why

擁有者 2026-12-09 回報：排程、待辦、建議、followup、記憶都用「#N」編號，對話裡同時出現時 AI 常搞不清 #1 指的是哪一種。擁有者決定編號加一個字母前綴（例如 `T-42`），AI 工具文字、控制台與 Mini App 一致顯示；資料庫 id 維持整數。

## What Changes

- 新增 domain 套件集中管理前綴：類型↔字母、整數→顯示字串、輸入字串→整數（含前綴不符的錯誤）。
- 前綴：待辦 `T`、排程 `S`、收件匣建議 `A`、followup `F`、記憶 `M`、專案 `P`。
- 所有對人或 AI 顯示這些編號的地方（MCP 工具回傳、Telegram 卡片與訊息、給 AI 的提示、控制台、Mini App）由 `#N` 改為 `<字母>-N`。
- 接受編號的 MCP 工具參數與 `/remember update|remove` 改為接受 `T-42`、`t-42`、`#42`、`42`、整數 42；帶錯前綴回「錯誤：…」。
- 控制台與 Mini App 共用一個 JS 格式化函式。
- 收件匣「加入待辦」API 回傳的 `ref` 一律為純數字字串（目前已有待辦時會回 `#12 等 2 筆`）。

## Non-Goals

- 資料庫 schema、id 型別與已存的 `todo_ref` 內容（維持純數字）。
- 心跳清單項目（是 HEARTBEAT.md 的序號，不是 id）、習慣、agent、同事群組問題、Telegram chat id。
- Telegram callback data 與 AI 以 JSON 整數回覆的內部協定（`duplicate_of`、群組成員 id）。
- 控制台目前沒顯示編號的地方（排程、followup）不新增顯示。

## Capabilities

### New Capabilities

- `entity-id-prefix`：編號前綴的格式、解析與適用範圍。

### Modified Capabilities

(none)

## Impact

- Affected specs: entity-id-prefix（新）。其他 14 份主規格情境中的 `#N` 依本規格「Prefixed ids supersede bare #N in other specs」解讀，不逐一改寫。
- Affected code: 新 domain 套件；services/mcp（todo/schedule/advice/followup/memory/general 工具、card、arguments、server schema）；domain/schedule、domain/followup、domain/memory、domain/inbox（advice_format、advice、advice_discussion、advice_discussion_errors、habit_analysis 的建議編號）、domain/heartbeat/preset.go 的建議文字、domain/project、domain/command；services/inbox、services/scheduler、services/conversation；controllers/inbox；views/js、views/mini；contract-tests/harness。
- 測試：上述套件單元測試、contract-tests、scripts/test-views.cjs、scripts/test-mini.cjs。