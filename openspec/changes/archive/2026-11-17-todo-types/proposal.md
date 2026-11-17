## Why

待辦要能分類（例如工作、生活），而且分類清單要由運營者在設定頁自己管理，不必改程式，也避免大腦自創同義分類。這是待辦擴充的第一份，後續 `todo-fields` 會讓待辦引用這份清單。

## What Changes

- 新增 `todo_types` 資料表：類型名稱唯一、可排序。
- 新增 `GET/POST /api/todo-types` 與 `PATCH/DELETE /api/todo-types/{id}`：列出、新增、改名、調整順序、刪除。
- 設定頁 System 標題下新增「待辦類型」分組：列出類型，可新增、改名、上下移動、刪除；變更立即生效，不經過儲存列與套用。
- 刪除前以確認對話框說明會有幾筆待辦變成「無類型」；刪除後這些待辦的類型清空，待辦本身不刪除（`todo-fields` 加入 `type_id` 後生效）。

## Non-Goals

- 不在本 change 為待辦加上類型欄位或 MCP 參數（屬於 `todo-fields`）。
- 不提供類型顏色、圖示或多層分類。
- 不預建任何類型；清單一開始為空。

## Capabilities

### New Capabilities

- `todo-types`：待辦類型清單的儲存與 HTTP API。

### Modified Capabilities

- `settings-web-ui`：設定分組清單加入「待辦類型」分組及其管理操作。

## Impact

- 後端：src/db/schema.sql、src/db/store.rs、src/db/userdata.rs、src/settings/handlers.rs、src/settings/mod.rs、src/settings/tests.rs。
- 前端：src/static/index.html、src/static/js/settings/（新增或擴充類型管理）、src/static/css/pages.css、scripts/test-control-panel.cjs。
- 資料庫：新增資料表；上線前備份 telebrain.db、-wal、-shm。