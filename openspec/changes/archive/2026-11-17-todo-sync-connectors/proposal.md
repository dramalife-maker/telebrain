## Why

待辦一律存在本地，但運營者也需要把部分待辦同步到外部系統（例如 Notion），而且外部服務不只一種。這份先建立「連接器」設定：用設定描述如何呼叫外部 MCP 工具，讓下一份 `todo-sync-engine` 依類型定時推送。外部比較與拉回本地延後到之後的 change。

## What Changes

- 新增 MCP 客戶端能力（`rmcp` client 與 streamable HTTP client transport）。
- 新增連接器資料：名稱、啟用、MCP 網址與 token、新增工具與參數範本、取得外部編號的路徑、更新工具與參數範本、狀態值對應。
- 參數範本為 JSON，以 `{{欄位}}` 佔位符帶入待辦欄位；整個字串就是一個佔位符時代入型別值（空值為 null），嵌在文字中時代入文字。
- 待辦類型可指定一個連接器；另可設定一個預設連接器接收沒有類型的待辦。
- HTTP API：連接器 CRUD（token 只能取代、不回傳）、讀取外部工具清單、預覽參數（不呼叫外部）、試推一筆（經確認後真的建立一筆並回報取得的外部編號）。
- 設定頁 System 下新增「外部同步」分組：連接器清單與編輯、類型對應、預設連接器；內建 notion-reporter 預設範本。

## Non-Goals

- 不實際定時推送（屬於 `todo-sync-engine`）。
- 不讀取外部待辦、不比較、不拉回本地。
- 不支援 streamable HTTP 以外的 MCP 傳輸（例如 stdio）。
- 不自動刪除外部項目。

## Capabilities

### New Capabilities

- `todo-sync-connectors`：連接器設定、參數範本、外部工具探查與試推。

### Modified Capabilities

- `todo-types`：類型可指定連接器。
- `settings-web-ui`：新增「外部同步」設定分組。

## Impact

- 相依：Cargo.toml 的 `rmcp` 加上 client 與 streamable HTTP client 功能。
- 後端：src/db/schema.sql、src/db/store.rs、src/db/userdata.rs（或新檔 src/db/todo_sync.rs）、新檔 src/todo_sync/（連接器、範本、MCP 客戶端）、src/settings/handlers.rs、src/settings/tests.rs。
- 前端：src/static/index.html、新檔 src/static/js/settings/todo-sync.js、src/static/js/settings/todo-types.js、src/static/css/pages.css、scripts/test-control-panel.cjs、docs/design/frontend.md。
- 外部：讀取工具清單與試推會連到運營者設定的 MCP 網址；試推會在外部真的建立一筆。
- 資料庫：新增資料表與欄位；上線前備份 telebrain.db、-wal、-shm。