## Context

盤點（2026-12-09）：Go 端 `#%d`／`"#"+` 分散在約 15 個檔案，沒有共用格式化函式；MCP id 參數除 `mytodo_update.advice_id`（`FlexibleID`，services/mcp/arguments.go:57，todo_tools.go:147-155）外都是 `int64`。前端在 views/js 與 views/mini 各自拼 `#`+id；`views/js/shared/advice-memo.js`（`adviceTodoIds`／`adviceTodoLabel`）兩邊共用。

主要位置：
- 待辦：services/mcp/card.go:63、todo_tools.go:81,160,238,240,324,363；domain/inbox/advice.go:75-83 `TodoLabel`；services/inbox/telegram.go:242-247 `displayReference`；services/inbox/advice_close.go:23。
- 排程：domain/schedule/schedule.go:337 `Line`、lifecycle.go:16,26；services/mcp/schedule_tools.go:118-244；services/scheduler/scheduler.go（:221,228,262,321-347,416）、agent.go:105,127,143。
- 建議：domain/inbox/advice_format.go:66,94、advice_discussion.go:23,32-33、advice_discussion_errors.go:41,53、habit_analysis.go:83；domain/heartbeat/preset.go:159,161；services/inbox/advice.go:31、autoask.go:25-26,361；services/mcp/advice_tools.go:97-141、todo_tools.go:347。
- followup：domain/followup/followup.go:147 `Line`；services/mcp/followup_tools.go；services/scheduler/followup.go:82-117、提示 :253-255。
- 記憶：domain/memory/memory.go:153,155,185、details.go:70；services/mcp/memory_tools.go；services/conversation/commands.go:212-242；domain/command/command.go:223,231。
- 專案：domain/project/project.go:57；services/mcp/general_tools.go:252；views/js/data/projects.js:280。
- 前端：見 proposal Impact；views/mini 的 inbox.js、thread.js、todos.js。
- 收件匣加入待辦 API：controllers/inbox/controller.go:283,382 的 `ref` 來自 application/inbox/command/advice.go:68（已有待辦時用 `TodoLabel`）與 :88,134（純數字）。

## Decisions

### 前綴表（唯一來源）

| 類型 | 字母 |
|---|---|
| 待辦 | T |
| 排程 | S |
| 收件匣建議 | A |
| followup | F |
| 記憶 | M |
| 專案 | P |

- Go：新套件 `domain/entityref`：
  - `type Kind`，常數 `Todo`、`Schedule`、`Advice`、`Followup`、`Memory`、`Project`，各自有字母與中文名稱（待辦、排程、建議、followup、記憶、專案）。
  - `Format(kind, id int64) string` → `T-42`。
  - `Parse(kind, input string) (int64, error)`：去頭尾空白；接受 `<字母>-N`（字母大小寫皆可）、`#N`、`N`；N 必須是正整數。字母是其他類型時回 `*MismatchError`，訊息「S-3 是排程編號，這裡要待辦編號（T-…）」；其他格式回「無法辨識的待辦編號：<input>」。
- JS：新檔 `views/js/shared/entity-ref.js`，提供同一張表與 `formatEntityRef(kind, id)`；控制台與 Mini App 都載入它（載入順序依 docs/design/frontend.md）。`adviceTodoLabel` 改用它。
- 兩邊的表必須一致：Go 單元測試把表輸出成固定字串，`scripts/test-views.cjs` 讀 entity-ref.js 比對同一字串。

### 顯示

- 所有原本顯示 `#N`（或 `id=N`、`編號 N`、`建議 #N`）給人或 AI 的地方改用 `Format`。
- `TodoLabel`：一筆 `T-12`；多筆 `T-12 等 2 筆`。
- `displayReference`：`todo_ref` 全為數字時顯示 `T-N`；不是數字時原樣（相容外部值）。
- 給 AI 的提示中要它帶回工具的編號（followup 提示 `followup_id=F-4`、建議討論 `advice_id 為 A-17`）也用前綴；對應工具必須接受。
- AI 以 JSON 回覆的整數欄位（advice_analysis `duplicate_of`、advice_group 成員 id）與其提示中的 `- id %d`、`Member id %d` 不改。
- 心跳預設檢查給 AI 的事實文字中的建議編號（preset.go:159,161）改前綴；內部 key（`todo:%d`、`advice:%d`）不改。

### 輸入

- MCP 參數 `todo_id`、`schedule_id`、`advice_id`（含 `mytodo_add`、`mytodo_update`）、`followup_id`、`memory_id`、`ids`（memory，陣列元素）改用共用的彈性型別：JSON 字串或整數皆可，字串走 `entityref.Parse(對應 kind)`；整數直接用。schema 型別改為 `["string","integer"]`，描述寫「例如 T-42」。
- 解析錯誤回「錯誤：<訊息>」，不呼叫後續動作。
- `/remember update <id>`、`/remember remove <id>` 用 `Parse(Memory, …)`。
- 舊 session 沿用舊 schema（整數）仍可用。

### API 與前端

- HTTP API 的 id 欄位維持數字；`todo_ref` 維持純數字字串。
- 收件匣加入待辦 API 的 `ref` 一律回最新待辦 id 的純數字字串（不再回 `TodoLabel`）；前端自行格式化。
- 控制台、Mini App 顯示建議、待辦、記憶、專案編號處改用 `formatEntityRef`；Mini App toast「已加入待辦 T-N」。

### 規格優先順序

- 其他主規格情境中寫 `#N` 的編號，自本變更起以 `<字母>-N` 為準；本變更不逐一改寫那些情境。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - `domain/entityref` 單元測試：各類型格式化；Parse 接受 `T-42`、`t-42`、`#42`、`42`、前後空白；拒絕 `S-3`（給待辦）、`T-0`、`T-`、`abc`、負數，訊息如上。
  - services/mcp：每個工具至少一個「帶前綴」「帶錯前綴」案例；回傳文字含前綴。
  - followup 提示與建議討論提示帶前綴，且 AI 照帶回時工具接受（單元或契約測試）。
  - `/remember remove M-9` 與 `/remember remove 9` 皆可。
  - controllers/inbox：已有待辦時 accept 的 `ref` 為純數字。
  - test-views／test-mini：各畫面顯示前綴；JS 表與 Go 表一致。
  - 契約測試（`GOWORK=off`）：harness 的 `ParseScheduleIDFromMCP`、memory 的 `#(\d+)` 改認前綴。