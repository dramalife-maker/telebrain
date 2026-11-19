## Why

設定外部同步連接器需要填寫新增／更新工具、JSON 參數範本、外部編號路徑與狀態對應，運營者多半不知道怎麼填。運營者只要提供 MCP 網址與 token，就可以由 AI 依外部伺服器的工具清單預填其餘欄位，運營者再檢查與試推。

## What Changes

- 新增 `POST /api/todo-connectors/suggest`：以表單目前的網址與 token（token 規則同 `POST /api/todo-connectors/tools`）讀取工具清單，交給目前設定的大腦 agent 在不掛工具、拒絕權限的獨立 session 分析，回傳建議的新增工具、新增參數範本、更新工具、更新參數範本、外部編號路徑、狀態對應、需要運營者補填的欄位與說明。不寫入任何資料。
- 工具清單內容（名稱、說明、參數格式）視為不可信資料；AI 輸出嚴格驗證：工具名稱必須在清單內、範本只能用合法佔位符且通過既有範本驗證，不合格回錯誤。
- AI 只讀取工具清單，不呼叫外部伺服器的任何工具。
- 設定頁連接器編輯器新增 `讓 AI 幫我填`：把建議填進表單但不儲存；已有內容時先確認是否覆蓋；標示需要補填的欄位、顯示說明，並提示用 `試推一筆` 確認外部編號路徑。

## Non-Goals

- 不自動儲存、不自動試推。
- 不讓 AI 呼叫外部伺服器的工具（包括看似唯讀的查詢工具）。
- 不提供多輪對話式調整。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `todo-sync-connectors`：新增 AI 建議設定端點。
- `settings-web-ui`：連接器編輯器新增 AI 預填。

## Impact

- 後端：src/todo_sync/（新增建議模組、http.rs）、src/settings/handlers.rs、src/settings/tests.rs；沿用 src/inbox/advice_agent.rs 的隔離 ACP session 作法（必要時抽成共用）。
- 前端：src/static/js/settings/todo-sync.js、src/static/index.html、src/static/css/pages.css、scripts/test-control-panel.cjs。
- 相依：須在 `todo-connector-probe-tools` 完成後實作（共用無須儲存的讀取工具清單與 token 規則）。