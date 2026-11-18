## Problem

在設定頁新增待辦同步連接器時，`讀取工具清單` 要求先儲存，但儲存又要求必須填入 `新增工具`。使用者在讀到工具清單之前不知道該填哪個工具，因此新連接器無法完成設定（2026-11-18 使用者實測回報）。

## Root Cause

- 前端 `loadTodoSyncTools`（`src/static/js/settings/todo-sync.js`）在 `todoSyncEditingId` 為空時直接顯示「請先儲存連接器，再讀取工具清單」，不送請求。
- 後端只提供 `POST /api/todo-connectors/{id}/tools`，必須有已儲存的連接器 id。
- 儲存時 `normalize_connector`（`src/db/todo_sync.rs`）要求 `create_tool` 非空。

## Proposed Solution

新增不需儲存的 `POST /api/todo-connectors/tools`，以表單目前的 MCP 網址與 token 讀取工具清單，不寫入任何資料：

- body：`url`（必填，http／https）、`token`（選填）、`id`（選填，編輯既有連接器時帶入）。
- token 來源：請求帶非空 `token` 時使用它；否則只有在 `id` 對應的連接器存在、且 `url` 與其已存網址相同時，才使用已存 token；其他情況不帶 token，避免把已存 token 送到另一個網址。
- 前端 `讀取工具清單` 一律改用此端點，傳入表單目前的網址、token 欄位（有填時）與編輯中的 id；網址空白時提示「請先填寫 MCP 網址」。
- 既有 `POST /api/todo-connectors/{id}/tools` 保留不變。

## Non-Goals

- 放寬儲存時 `create_tool` 必填的驗證。
- 變更 preview、test-push 端點（仍需先儲存）。
- 工具清單的顯示樣式。

## Success Criteria

- 新增連接器時，只填 MCP 網址（與需要時的 token）就能讀到工具清單並點 `用於新增` 帶入，之後可直接儲存。
- 編輯既有連接器且網址未改時，不重新輸入 token 也能讀取清單（使用已存 token）。
- 編輯時網址已改且未填新 token，請求不帶已存 token。
- 端點不建立、不修改任何連接器資料。
- `cargo test --lib` 與 `node scripts/test-control-panel.cjs` 新增案例通過。

## Impact

- Affected specs: todo-sync-connectors
- Affected code:
  - Modified: src/todo_sync/http.rs, src/settings/handlers.rs, src/settings/tests.rs, src/static/js/settings/todo-sync.js, scripts/test-control-panel.cjs
  - New: none
  - Removed: none
