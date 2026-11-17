## 1. 類型清單後端

- [x] 1.1 符合「Todo type list storage」與「Todo type API」：新增 `todo_types` 表（冪等建立）與 userdata 存取函式，實作 `GET/POST /api/todo-types`、`PATCH/DELETE /api/todo-types/{id}`（名稱 trim、1～20 字、唯一；PATCH 可改名與 sort_order；DELETE 回 `cleared`，本 change 恆為 0；未知 id 404；store 不可用 503；同源檢查）。`todo_count` 本 change 恆為 0，但查詢需寫成之後 todos 有 `type_id` 時可直接計數的形式（例如欄位不存在時回 0）。驗證：src/settings/tests.rs 與 src/db 測試涵蓋 spec 各 scenario，`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新增 warning。

## 2. 設定頁分組

- [x] 2.1 [after: 1.1] 符合「Todo type group in settings」：設定頁 System 標題下新增 `待辦類型` 分組（摘要、清單、改名、上下移、刪除、新增），操作立即呼叫 API、不進儲存列與待套用，刪除用共用確認框並在有待辦時顯示 `<n> 筆待辦會變成無類型`，錯誤顯示在欄位旁並保留輸入，可被設定搜尋找到。驗證：scripts/test-control-panel.cjs 新增測試涵蓋 spec 四個 scenario 與上下移停用狀態（mock API），`node scripts/test-control-panel.cjs` 全過。