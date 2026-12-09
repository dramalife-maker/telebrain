## Why

擁有者 2026-12-09 要調整控制台「編輯待辦」彈窗：待辦的 params（key／value 的 JSON）目前只顯示連接器定義的欄位、而且用中文 label；要改成表格完整呈現，並改雙欄版面避免太長。原型 `dist/proto/todo-editor.html`（截圖 todo-editor.png）已確認。

## What Changes

- 彈窗改雙欄（寬 920px；視窗窄於 760px 變單欄）：左欄標題、狀態、時間、內文；右欄類型、參數表格、來源。
- 參數表格（key／value）：
  - 先列連接器定義的參數：顯示原始 key（不翻譯，label／description 放 tooltip）、必填標 `*`、`default` 當 placeholder、有選項用下拉；key 不能改名或刪除。
  - 再列 params 裡其他 key：key 可編輯、垃圾桶圖示可刪除；「＋ 新增參數」加列。不顯示「自訂」標籤。
  - `看 JSON` 切換顯示實際會存的 JSON。
  - 值清空＝刪除該 key；換類型時新連接器沒有的 key 保留為一般列；空白或重複 key 擋存檔。
  - 沒有連接器時表格仍顯示（可看、可新增）。
- 手機 Mini App 的編輯待辦也加同一套參數表格（窄螢幕每列 key 在上、value 在下）。
- 來源移到右欄底部；配合 advice-multi-todo，連到的建議卡另有其他待辦時一併列出。

## Non-Goals

- params 的 API 或合併規則。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `daily-planning`：修改「Todo editor dialog」（雙欄）。
- `todo-connector-params`：修改「Parameter editing in the settings page and console」（主控台參數表格）。
- `mini-app-ui`：新增「Mini App todo sheet shows a parameter table」（擁有者要求手機版也要）。

## Impact

- Affected specs: daily-planning, todo-connector-params, mini-app-ui
- Affected code: views/index.html（#todo-editor-dialog）、views/js/planning/todos.js（:591、:736、:847 參數區）、views/js/schedule/automation.js:25、views/css/pages.css
- 手機：views/mini/todos.js（miniTodoSheet）、Mini App 閘道允許清單（連接器參數定義，唯讀、不含 token／URL）
- 測試：scripts/test-mini.cjs；scripts/test-views.cjs（既有 #todo-editor-params 測試改用 key，例如 `指派人 *` 改 `assignee *`）