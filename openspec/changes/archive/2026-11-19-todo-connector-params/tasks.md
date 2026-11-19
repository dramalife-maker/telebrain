## 1. 資料與連接器

- [x] 1.1 落實 Requirement「Connector parameter definitions」與 design「參數定義存在連接器」：`src/db/schema.sql` 與 `src/db/store.rs`（`ensure_column`）新增 `todo_connectors.params`（預設 `'[]'`）、`todos.params`、`todo_types.ai_instruction`（預設 `''`）；`normalize_connector`（`src/db/todo_sync.rs`）驗證參數定義規則；連接器 API GET 回傳、POST／PATCH 接受 `params`（PATCH 未帶時保留）。驗證：`src/settings/tests.rs` 新增定義儲存、名稱格式、重複名稱、超過 10 個、PATCH 保留的測試；舊資料庫啟動後欄位存在的測試。修改前新測試須失敗。
- [x] 1.2 落實 Requirement「Parameter placeholders and value resolution」、MODIFIED「Argument templates」與 design「範本引用」「待辦參數值與取值順序」：`src/todo_sync/template.rs` 支援 `{{param.<name>}}`（未定義名稱為未知佔位符）；渲染時依待辦值 > 預設 > 空白取值。驗證：template.rs 單元測試涵蓋三種取值、整串與嵌入兩種渲染、未定義參數儲存被拒、刪除仍被引用的參數被拒。 [after: 1.1]

## 2. 同步與類型

- [x] 2.1 落實 Requirement「Missing required parameters hold the push」：`src/todo_sync/engine.rs` 渲染前檢查必填參數，缺值時不呼叫外部、記 `缺少參數：<labels>`，不影響同輪其他待辦，補值後下一輪推送。驗證：engine 測試以 `src/todo_sync/fake.rs` 斷言缺值時無工具呼叫、`last_error` 文字、補值後有呼叫且錯誤清除。 [after: 1.2]
- [x] 2.2 落實 Requirement「Todo type instruction for the brain」：類型 API GET 回傳、PATCH 接受 `ai_instruction`（1000 字上限）。驗證：`src/settings/tests.rs` 新增讀寫與超長 400 的測試。 [after: 1.1]

## 3. 大腦工具

- [x] 3.1 落實 Requirement「Brain tools for connector parameters」與 design「MCP：`mytodo_type_list` 與 `params`」：`src/mcp/tools.rs` 新增 `mytodo_type_list`（含無類型項目），`mytodo_add`／`mytodo_update` 接受 `params`（合併、空字串刪除、上限檢查），`mytodo_list` 附上 params，更新 `TOOL_NAMES` 與工具說明；`src/brain.rs` 預設 briefing 加上先查類型說明的指示。驗證：tools.rs 測試涵蓋 type_list 輸出、add 寫入、update 合併與刪除、超限錯誤；brain.rs 測試斷言預設 briefing 含 `mytodo_type_list`；`TOOL_NAMES` 數量測試同步更新。 [after: 2.2]

## 4. 介面

- [x] 4.1 落實 Requirement「Parameter editing in the settings page and console」的設定頁部分：連接器編輯器 `額外參數` 區塊（新增、編輯、刪除列，隨連接器儲存）；類型 `給大腦的說明` textarea。驗證：`scripts/test-control-panel.cjs` 新增參數列儲存與類型說明儲存的案例（修改前失敗）。 [after: 1.1, 2.2]
- [x] 4.2 落實同一 Requirement 的控制台部分：`POST /api/todos`、`PATCH /api/todos/{id}` 接受 `params`、回應帶 `params`；`src/static/js/planning/todos.js` 待辦對話框依類型解析出的連接器顯示參數欄位並送出。驗證：`src/settings/tests.rs` 新增待辦 API params 測試；控制台測試新增顯示欄位、儲存、無連接器隱藏的案例（修改前失敗）。 [after: 1.1, 4.1]
- [x] 4.3 落實 MODIFIED「AI-suggested connector settings」與「AI fill in the connector editor」及 design「AI 建議改回傳參數定義」：suggest 回應以 `params` 取代 `needs_input` 並納入驗證；設定頁把 `params` 填入參數區塊並顯示必填無預設提示。驗證：suggest 相關 Rust 測試依新格式更新並新增「引用未建議參數 502」；控制台測試新增 AI 填入參數列與提示文字的案例。 [after: 1.2, 4.1]

## 5. 整體驗證

- [x] 5.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`、`node scripts/test-control-panel.cjs`（連跑兩次），回報實際數字。 [after: 2.1, 3.1, 4.2, 4.3]
