## 1. 連接器資料與範本

- [x] 1.1 符合「Todo connector storage」「Argument templates」「External id extraction」：新增連接器資料表、類型的 `connector_id`、同步設定（預設連接器、間隔小時，預設 3）；實作範本解析與渲染（整串佔位符代入型別值、嵌入代入文字、未知佔位符拒絕、status 對應 null 時移除該鍵）與外部編號路徑解析。驗證：單元測試涵蓋這三個 requirement 的全部 scenario，`cargo test` 全過。

## 2. MCP 客戶端與 API

- [x] 2.1 [after: 1.1] 符合「Connector API」「Connector routing configuration」「Todo type API」：Cargo.toml 為 `rmcp` 加上 client 與 streamable HTTP client 功能；實作以設定的 URL 與 Bearer token 連線、列出工具、呼叫工具（30 秒逾時、錯誤回 502）；連接器 CRUD（token 不回傳、只回 token_set 與末四碼、PATCH 不帶 token 保留）、tools、preview（不連線）、test-push；`/api/todo-sync/settings`；`PATCH /api/todo-types/{id}` 接受 connector_id。驗證：src/settings/tests.rs 以本機假 MCP 伺服器（測試內起的 rmcp server）涵蓋各 scenario，含連線被拒回 502、preview 不送請求、token 不外洩，`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新 warning。

## 3. 設定頁

- [x] 3.1 [after: 2.1] 符合「External sync group in settings」：設定頁 System 下新增「外部同步」分組（間隔、預設連接器、類型對應、連接器清單與編輯器、讀取工具清單、預覽、試推需確認、套用 notion-reporter 範本、刪除確認、搜尋），立即生效、不進儲存列；notion-reporter 範本以 `create_task`／`update_task` 的必填欄位寫成，`project_id` 等需運營者填的值以明顯的佔位文字表示；新 JS 檔同步 docs/design/frontend.md。驗證：scripts/test-control-panel.cjs 新增測試涵蓋全部 scenario（mock API），`node scripts/test-control-panel.cjs` 全過，hover 對比測試仍通過。