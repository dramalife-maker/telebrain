## 1. projects 模組：管理員列表與更新

- [x] 1.1 寫失敗測試：`list_all` 回傳含停用列，並帶 aliases／enabled／system_prompt（Requirement「Desktop project catalog CRUD」；Decision「列表含停用列」「寫入走 projects 模組」）。驗證：`cargo test` 該測試失敗。
- [x] 1.2 寫失敗測試：`update` 可改 name／path／writable／enabled；path 不是存在目錄時失敗且列不變；重複 name 失敗（Decision「writable 桌面可改」）。驗證：`cargo test` 該測試失敗。
- [x] 1.3 實作 `list_all` 與 `update`（path 走 `resolve_path`）；`add` 仍預設唯讀且 enabled。更新 `commands.rs` 註解：writable 由人手路徑（slash 或桌面）切換，MCP 仍不能寫。驗證：1.1、1.2 通過；既有 `add`／`remove` 測試仍通過。

## 2. Loopback REST `/api/projects`

- [x] 2.1 寫失敗測試：有 store 時 POST＋GET round-trip；aliases 為字串陣列；無 store 時 GET／POST 503（Requirement「Project catalog API is loopback REST」；Decision「REST 掛 settings router」）。驗證：settings HTTP 測試失敗。
- [x] 2.2 寫失敗測試：PUT 改 writable／enabled；DELETE 未知 id 404；缺目錄 POST 400 且不寫列。驗證：測試失敗。
- [x] 2.3 在 settings router 掛 `GET`／`POST /api/projects` 與 `PUT`／`DELETE /api/projects/{id}`，呼叫 projects 模組。驗證：2.1、2.2 通過。

## 3. 桌面專案工具

- [x] 3.1 寫失敗測試：`PAGE_HTML` 含左欄「專案」、`data-tool="project"`、`?view=project`、`/api/projects`；工具順序為狀態／日誌／記憶／專案／設定；專案面板不含儲存／套用（Requirement「App-level tools」；Decision「左欄第五工具「專案」」）。驗證：`cargo test page_html` 或新增斷言失敗。
- [x] 3.2 專案工具 UI：列表、新增表單（名稱／路徑／可寫／啟用／說明／aliases／system prompt）、就地儲存、刪除；無 store 顯示不可用。不提供提議列表或 session switch（Decision「不含提議與 session switch」）。驗證：3.1 通過；手動或測試斷言表單欄位與 `/api/projects` 呼叫存在。
