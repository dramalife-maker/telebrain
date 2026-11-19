## Why

外部同步連接器的參數範本只能帶待辦本身的欄位（`{{title}}`、`{{due_date}}`…）。外部工具常需要額外參數（例如 Notion 的 project、指派人），目前只能把值寫死在 JSON 範本裡，所有待辦都送同一個值；「讓 AI 幫我填」也只能把這些參數標成 `需要你填寫`，要使用者自己改 JSON。使用者要求這類參數不寫死，改成：連接器宣告需要哪些參數並可給預設值，每筆待辦可以有自己的值；待辦類型附一段給大腦的說明，讓大腦在建立該類型待辦時知道要先問使用者，或自行填入。

## What Changes

- 連接器新增「額外參數」定義：名稱、顯示名稱、說明、是否必填、預設值。參數範本可用 `{{param.<名稱>}}` 引用已定義的參數。
- 待辦新增參數值（名稱 → 文字）；推送時的取值順序是待辦的值、連接器預設值、空白。
- 必填參數沒有值時，該筆待辦不推送，同步狀態記為 `缺少參數：<顯示名稱>`；補上後下一輪自動推送。
- 待辦類型新增「給大腦的說明」文字。
- 新增 MCP 工具 `mytodo_type_list`：列出各類型的說明，以及該類型對應連接器的參數定義。`mytodo_add`、`mytodo_update` 接受 `params`。大腦依類型說明決定先問使用者或自行填值。
- 設定頁：連接器編輯器可編輯參數定義；類型設定可編輯給大腦的說明。
- 控制台待辦編輯對話框：依該待辦會用到的連接器，顯示參數欄位，以預設值作為提示文字。
- 「讓 AI 幫我填」改為回傳參數定義，並在範本中使用 `{{param.<名稱>}}`，取代原本的 `needs_input` 標記。

## Non-Goals

- 自動同步時暫停等待使用者回答（缺值就不推送，不會卡住整輪）。
- 參數值的型別驗證（一律存文字，由外部系統判斷）。
- 參數值加密（參數不是秘密；秘密仍放在 token）。

## Capabilities

### New Capabilities

- `todo-connector-params`：連接器參數定義、待辦參數值、類型給大腦的說明、MCP 工具、缺值時不推送，以及對應的設定頁與控制台欄位。

### Modified Capabilities

- `todo-sync-connectors`：參數範本支援 `{{param.<名稱>}}`；AI 建議回傳參數定義，取代 `needs_input`。
- `settings-web-ui`：AI 填寫後依參數定義填入參數編輯區，取代 `需要你填寫` 標記。

## Impact

- Affected specs: todo-connector-params（新）、todo-sync-connectors、settings-web-ui
- Affected code:
  - Modified: src/db/schema.sql, src/db/store.rs, src/db/todo_sync.rs, src/db/userdata.rs, src/todo_sync/template.rs, src/todo_sync/engine.rs, src/todo_sync/http.rs, src/settings/handlers.rs, src/settings/tests.rs, src/mcp/tools.rs, src/brain.rs, src/static/index.html, src/static/js/settings/todo-sync.js, src/static/js/planning/todos.js, src/static/css/pages.css, scripts/test-control-panel.cjs
  - New: none
  - Removed: none
- 資料庫：`todo_connectors.params`、`todos.params`、`todo_types.ai_instruction` 三個新欄位，上線前須備份。
