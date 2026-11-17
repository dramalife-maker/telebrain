## Why

待辦只有一欄 `content`、一個期限和狀態，無法分類、無法表示計畫開始時間、不知道從哪裡來、不知道何時完成，大腦也沒有工具修改既有待辦。這是待辦擴充的第二份，接在 `todo-types` 之後。

## What Changes

- `todos` 新增欄位：`title`（標題）、`type_id`（引用 `todo_types`）、`start_at`（計畫開始時間）、`completed_at`（完成時間）、`source_type` 與 `source`（來源）。`content` 改作內文，可為空字串。
- 舊待辦不搬資料：`title` 留空，顯示時以 `content` 代替標題。
- 狀態變成 `done` 時記錄 `completed_at`，離開 `done` 時清空；既有 `done` 待辦以 `updated_at` 回填一次。
- 來源：控制台新增為 `manual`；收件匣候選加入為 `inbox_candidate`（記聊天、話題、訊息編號）；大腦在聊天裡新增為 `chat`（記聊天與話題）；在收件匣建議討論中新增為 `inbox_advice`（記建議編號）。
- HTTP：`GET /api/todos` 與 `GET /api/calendar` 回傳新欄位；`POST /api/todos` 接受新欄位；`PATCH /api/todos/{id}` 除狀態外可修改標題、內文、類型、開始時間與期限。
- MCP：`mytodo_add` 改以 `title` 為主並接受內文、類型名稱、開始時間與來源參數；新增 `mytodo_update`；`mytodo_list` 顯示標題、類型、開始時間與期限。
- `todo-types` 的 `todo_count` 與刪除時的 `cleared` 改為實際計數，刪除類型時清空引用它的待辦類型。

## Non-Goals

- 不改控制台畫面（顯示新欄位與編輯畫面屬於 `console-todo-editor`）。
- 不把舊待辦的 `content` 搬到 `title`。
- 不支援一筆待辦多個來源、多個類型或標籤。
- 不改外部待辦目的地（`mcp_agent`）的寫入內容。
- 開始時間不影響待辦是否顯示或排序。

## Capabilities

### New Capabilities

- `todo-record`：待辦欄位語意（標題與內文、類型、開始時間、完成時間、來源）。

### Modified Capabilities

- `daily-planning`：Todo list API、Todo write API、Calendar API 帶出或接受新欄位。
- `kiro-acp-brain`：mytodo MCP 工具集加入 `mytodo_update` 並擴充參數。
- `todo-types`：類型使用計數與刪除清空生效。

## Impact

- 後端：src/db/schema.sql、src/db/store.rs、src/db/userdata.rs、src/settings/handlers.rs、src/settings/tests.rs、src/mcp/tools.rs、src/inbox/sink.rs、src/brain.rs（預設 briefing 的待辦工具說明）。
- 資料庫：新增欄位與一次性回填；上線前備份 telebrain.db、-wal、-shm。