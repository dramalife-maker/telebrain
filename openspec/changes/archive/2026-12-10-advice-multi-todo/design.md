## Context

- `inbox_advice_batches.todo_ref`：單一待辦編號（十進位文字）；`linkAdviceTodo` 只在 `todo_ref IS NULL` 時寫入（inbox_advice_todo.go:23-33）。
- 結案與重開：`resolveAdviceOfTodo`、`reopenAdviceOfTodo`、`followTodoStatus` 都以 `todo_ref = ?` 比對（:35-82）。
- `todos` 有 `source_type`、`source`（schema.sql:16-17）；`mytodo_add` 帶 `advice_id` 時來源記為 inbox_advice。
- 讀 `todo_ref` 的地方：services/inbox/advice.go、advice_buttons.go、advice_close.go、domain/inbox/advice_autoask_rules.go、application/inbox/query/list.go、controllers/inbox/controller.go、database/repository/heartbeat_source.go 等。

## Decisions

- 資料（dev:dba 已審）：

  ```sql
  CREATE TABLE IF NOT EXISTS inbox_advice_todos (
    advice_id  INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
    todo_id    INTEGER NOT NULL REFERENCES todos(id) ON DELETE CASCADE,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (advice_id, todo_id),
    UNIQUE (todo_id)
  ) WITHOUT ROWID;

  -- 回填（冪等）
  INSERT OR IGNORE INTO inbox_advice_todos (advice_id, todo_id, created_at)
  SELECT b.id, t.id, b.updated_at FROM inbox_advice_batches b
  JOIN todos t ON t.id = CAST(b.todo_ref AS INTEGER)
  WHERE b.todo_ref GLOB '[0-9]*' AND b.todo_ref NOT GLOB '*[^0-9]*'
  ORDER BY b.id;
  ```

  - `created_at` 由 `stamp()` 寫入；migration 測試檢查 `foreign_key_check` 無輸出、重跑不變。
- `todo_ref` 保留為「最近連結待辦」的顯示快取，不再作為判斷依據：每次連結／解除／改連後在同一交易以 `UPDATE inbox_advice_batches SET todo_ref = (SELECT CAST(max(todo_id) AS TEXT) FROM inbox_advice_todos WHERE advice_id = :id) WHERE id = :id` 重寫。判斷「是否已連結」的地方（advice_buttons.go:114、advice_close.go:68,83、heartbeat_source.go:68 的 `has_todo`、advice.go:599）改查關聯表；`linkAdviceTodo` 拿掉 `todo_ref IS NULL` 條件。
- 重算 SQL（每次變動後兩句各跑一次，互斥；語句以 `UPDATE inbox_advice_batches` 開頭以符合寫入觀察者；`<closed>` 由 `todo.IsClosedStatus` 的集合產生）：
  - 結案：`WHERE id=:id AND <openPredicate> AND EXISTS(連結) AND NOT EXISTS(連結 JOIN todos 狀態不在 <closed>)`。
  - 重開：`WHERE id=:id AND resolved_by='todo' AND dismissed_at IS NULL AND status='sent' AND (NOT EXISTS(連結) OR EXISTS(連結 JOIN todos 狀態不在 <closed>))`。
- `followTodoStatus` 改為以 todo_id 查 advice_id 後重算；重算用傳入的同一個 tx（`_txlock=immediate` 不可另開連線）。
- 刪除待辦：刪除前先取 advice_id，刪除後重算（CASCADE 刪掉連結不會觸發狀態事件）。
- 改連：先 DELETE 舊連結再 INSERT 新連結（`UNIQUE(todo_id)`），兩張卡都重算並重寫 todo_ref。

- 結案規則（同一交易內，在待辦狀態改變、連結、解除之後重算該卡）：
  - 卡片為 open 且有連結、且全部連結的待辦都 closed → 結案 `resolved_by='todo'`。
  - 卡片 `resolved_by='todo'` 且（沒有連結，或有任一未 closed 的連結）→ 重新打開。
  - 卡片已略過或以其他原因結案 → 不動。
- 「已轉待辦」：open 且至少一筆連結。kind 在第一次連結時設為 action（沿用）。
- `mytodo_update.advice_id`：`FlexibleID`／字串；空字串解除；數字改連（先解除舊卡再連新卡，兩張卡都重算）；不存在的卡回錯誤「找不到建議 #N」。
- 顯示：卡片列出 `已轉待辦 #12、#15`；Telegram 按鈕文字在多筆時為 `已加入待辦 #12 等 2 筆`。

- 主規格 inbox-proactive-advice 的「加入待辦」按鈕需求（約 861-890 行）以 `todo_ref` 描述按鈕狀態：實作時改為「有連結」判斷；按鈕文字與行為不變，該需求不改寫。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - migration 測試（暫存 DB）：回填、唯一、跑兩次無變化。
  - repository 測試：兩筆待辦連同一卡、一筆完成不結案、兩筆都完成結案、其中一筆重開則卡片重開、解除最後一筆回待處理、改連到別卡兩邊重算、略過的卡不被改狀態。
  - MCP 測試：mytodo_add 連已有待辦的卡、mytodo_update 改連／解除／不存在。
  - 畫面測試：控制台與 Mini App 顯示多筆待辦編號。
  - 契約測試（`GOWORK=off`）。