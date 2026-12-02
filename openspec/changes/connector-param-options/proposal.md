## Why

擁有者 2026-12-02 決定：連接器的額外參數（例如「專案」）若有可選清單，由 telebrain 向外部服務抓回來存著，讓大腦建待辦時能從清單挑選。大腦本身不能呼叫外部連接器的工具，所以由 telebrain 抓取並快取。dev:dba 2026-12-02 審過資料表設計。

## What Changes

- 參數定義（`todo_connectors.params` JSON）新增選填的 `options_source`：`tool`、`args`（JSON 物件，不可含 `{{…}}` 佔位符）、`list_path`、`value_path`、`label_path`。`domain/todosync` 的 `Param` 補上這個欄位與驗證（目前會在重新編碼時被丟掉）。
- 新增兩張表（見 design.md）：`todo_connector_param_option_fetches`（每個參數一列：`source_hash`、`attempted_at`、`fetched_at`、`last_error`）與 `todo_connector_param_options`（`value`、`label`、`sort_order`），選項表以 FK cascade 掛在抓取表下，抓取表 cascade 掛在連接器下。
- 抓取：存檔成功後（非同步，不影響存檔結果）、每個同步週期、手動刷新 API 時，以連接器的網址與 token 呼叫 `options_source.tool`，依三個 path 解析。成功就在一個交易內整批取代該參數的選項；失敗保留舊選項只記 `last_error`。每個連接器同時只跑一次。
- 規則：超過 200 筆、value 空白或超過 500 字，整批算失敗（不截斷）；label 超過 100 字截斷；重複 value 取第一筆。參數被移除、改名或 `options_source` 改變時，清掉對應的舊選項。
- API：`GET /api/todo-connectors` 每個參數帶 `options`、`options_fetched_at`、`options_error`；新增 `POST /api/todo-connectors/{id}/params/{name}/refresh-options`。
- MCP `mytodo_type_list` 每個參數帶快取的選項清單（value、label）。
- 待辦照舊把選到的 value 存在 `todos.params`；值不在快取內也保留並照常推送。

## Non-Goals

- 大腦即時呼叫外部工具；連接器編輯畫面改版（另案 `connector-editor-redesign`）。

## Impact

- 影響規格：`todo-connector-params`。
- 影響程式：`domain/todosync`、`cmd/rdbms/migrate`（新 migration、`schema.sql`）、`database/repository`（todo sync）、`services/todosync`（抓取器、觸發點）、`controllers/todosync`、`services/mcp`（`mytodo_type_list`）、測試與契約測試。
