## 1. 資料欄位

- [x] 1.1 符合「Todo title and body」「Todo type reference」「Todo planned start」「Todo completion time」「Todo source」：`todos` 冪等新增 `title`、`type_id`、`start_at`、`completed_at`、`source_type`、`source`（舊列不搬資料），既有 done 列一次性以 updated_at 回填 completed_at；userdata 新增／修改／列出函式支援新欄位、完成時間進出 done 的規則、start 不晚於 due 的檢查與顯示標題 fallback；刪除類型清空引用並回傳筆數。驗證：src/db 測試涵蓋 todo-record 各 scenario（含回填與舊列 fallback），`cargo test` 全過。

## 2. HTTP API

- [x] 2.1 [after: 1.1] 符合「Todo list API」「Todo write API」「Todo type API」：`GET /api/todos` 與 `GET /api/calendar` 的待辦項目回傳新欄位；`POST /api/todos` 接受 title 等新欄位並保留只送 content 的相容行為，來源記 manual；`PATCH /api/todos/{id}` 可同時或單獨改狀態與欄位（省略不變、null 或空字串清除、驗證失敗 400 不改動）；todo-types 的 todo_count 與 cleared 實際計數。驗證：src/settings/tests.rs 涵蓋 daily-planning 與 todo-types 修改後的全部 scenario，`cargo test` 全過、`node scripts/test-control-panel.cjs` 全過（既有前端在相容行為下不需修改）。

## 3. MCP 與來源

- [x] 3.1 [after: 1.1] 符合「Personal todo MCP tools use the mytodo prefix」與「Todo source」：`mytodo_add` 改以 title 為主並接受 content、type（名稱）、start_at、due_at、chat_id、thread_id、advice_id（advice_id 不存在時回錯誤）；新增 `mytodo_update`；`mytodo_list` 顯示 id、狀態、顯示標題、類型、開始、期限；MytodoSink 記錄 inbox_candidate 來源；預設 brain briefing 的待辦說明改為：標題寫在 title、細節寫在 content、在聊天中新增時帶上前綴的 chat_id 與 thread、要改內容或期限用 mytodo_update。驗證：src/mcp/tools.rs、src/inbox/sink.rs 測試涵蓋 kiro-acp-brain 修改後的 scenario 與 inbox candidate 來源 scenario，`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新 warning。