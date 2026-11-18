## 1. 後端：免儲存讀取工具清單

- [x] 1.1 落實 Requirement「Connector API」的 `POST /api/todo-connectors/tools`：在 `src/todo_sync/http.rs` 新增 handler，於 `src/settings/handlers.rs` 註冊路由（同源檢查與既有連接器路由相同，且路由順序不得讓 `tools` 被當成 `{id}`）。body 驗證 `url`（沿用 `valid_mcp_url`）、選填 `token`、選填 `id`；token 規則：非空 `token` 優先，否則只有 `id` 存在且已存 URL 等於修剪後的 `url` 時用已存 token，其餘不帶 token；未知 `id` 回 404；不寫入任何資料；上游錯誤沿用 `upstream_error`（不洩漏 token）。驗證：`src/settings/tests.rs` 新增 `probe_tools_without_saved_connector`（回工具清單且連接器數仍為 0）、`probe_tools_reuses_token_for_same_url`、`probe_tools_drops_token_for_changed_url`、`probe_tools_rejects_bad_url`、`probe_tools_unknown_id_is_404`；以既有 fake MCP server（`src/todo_sync/fake.rs`）斷言實際收到的 Authorization。修改前新測試須失敗。

## 2. 前端：讀取工具清單不需先儲存

- [x] 2.1 `src/static/js/settings/todo-sync.js` 的 `loadTodoSyncTools` 改呼叫 `POST /api/todo-connectors/tools`，送出表單目前的 `todo-sync-url`、token 欄位（僅在 token 欄位處於輸入狀態且非空時）、編輯中的 `todoSyncEditingId`（有值時）；網址空白時顯示 `請先填寫 MCP 網址` 且不送請求；移除「請先儲存連接器，再讀取工具清單」。驗證：`scripts/test-control-panel.cjs` 新增案例：新增連接器只填網址即可讀清單並以 `用於新增` 帶入新增工具後成功儲存；網址空白時顯示提示且無請求送出；修改前案例須失敗。 [after: 1.1]

## 3. 整體驗證

- [x] 3.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`、`node scripts/test-control-panel.cjs`，回報實際數字。 [after: 2.1]
