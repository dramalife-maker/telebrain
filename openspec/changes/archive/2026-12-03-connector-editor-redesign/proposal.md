## Why

擁有者 2026-12-02：設定頁「外部同步 → 新增連接器」給一般使用者用，現在的 5 步側邊抽屜要手打工具名稱、手寫 JSON 參數範本、手打狀態值，排版也擁擠。擁有者確認原型（本 change 的 `source/connector.html`、`source/connector.png`）：

- 置中對話框（約 520 px），三段進度列：連線 → 對應欄位 → 試推與儲存；固定底部「上一步／下一步」。
- 連線：名稱、MCP 網址、存取金鑰（Token），附白話說明；按「連線並自動設定」。
- 對應欄位：AI 自動填好、可調整——建立工具用下拉選；參數用「對方欄位 ← 待辦欄位」對照表（待辦標題／內文／期限／開始／固定值／每筆待辦自行填寫）；選「每筆待辦自行填寫」就地展開額外參數（顯示名稱、預設值、必填、選項來源與已抓到的選項、重新抓取）；狀態用下拉（選項來自 schema 列舉，沒有就可輸入）；更新工具、外部編號位置、原始參數範本收在「進階」。
- 試推與儲存：白話摘要、待注意事項、試推一筆、「套用到哪些待辦類型」（勾選類型＋每個類型的「給大腦的說明」AI 草稿，可修改）、儲存後立即啟用。

## What Changes

- 依原型重做連接器編輯畫面（新增與編輯共用），取代現有側邊抽屜。
- 擴充「讓 AI 幫我填」（`POST /api/todo-connectors/suggest`）：除了既有的工具與範本，另回傳建議的額外參數（含 `options_source`）、每個欄位的對應、狀態對應，以及依參數擬好的「給大腦的說明」草稿。建議失敗時退回空白對照表，仍以下拉操作。
- 儲存時一併更新所勾選待辦類型的 `connector_id` 與 `ai_instruction`。
- 主控台待辦編輯視窗的參數欄位：參數有快取選項時改用下拉（顯示 label、存 value），保留原值即使不在清單；沒有選項時維持文字輸入。
- 依賴 `connector-param-options`（選項快取與 API）。

## Non-Goals

- 常見服務預設範本；大腦即時呼叫外部工具。

## Impact

- 影響規格：`todo-connector-params`（MODIFIED「Parameter editing in the settings page and console」）、`todo-sync-connectors`（既有編輯器、suggest 相關 requirement 需盤點後 MODIFIED／REMOVED）。
- 影響程式：`views/index.html`、`views/js/settings/todo-sync.js`、`views/js/settings/todo-types.js`、`views/js/planning/todos.js`、`views/css/`、`application/todosync`／`services/todosync` 的 suggest、`controllers/todosync`、`scripts/test-views.cjs`、契約測試。
