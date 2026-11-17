## Why

`todo-sync-connectors` 讓運營者設定好外部連接器與類型對應，但還沒有任何東西會真的推送。這份實作定時把本地待辦推到外部：依類型找連接器、記住本地與外部的對應、只推有變動的待辦、失敗下一輪重試，且不影響本地操作。

## What Changes

- 新增本地待辦與外部項目的對照表。
- 背景同步：每隔設定的小時數（預設 3）跑一輪，另提供立即同步；同一時間只跑一輪。
- 每輪：依類型（無類型用預設連接器）決定連接器；沒有對照的未完成或進行中待辦呼叫新增工具並記下外部編號；有對照且內容有變的呼叫更新工具；狀態對應為不同步的變化不推。
- 推送後才改類型：在新連接器建立一筆，舊對照標記為停止更新，外部項目保留原樣。
- 每個連接器記錄上次同步時間、成功與失敗筆數、最後錯誤；設定頁「外部同步」分組顯示並提供 `立即同步`。

## Non-Goals

- 不讀取外部、不比較、不拉回本地。
- 不刪除外部項目。
- 不在本地新增、修改待辦的當下即時推送。
- 不推送連接器啟用前已完成或已取消的待辦。

## Capabilities

### New Capabilities

- `todo-sync`：定時推送、對照表、變動判斷、重試與同步狀態。

### Modified Capabilities

- `settings-web-ui`：「外部同步」分組顯示同步狀態與立即同步。

## Impact

- 後端：src/db/schema.sql、src/db/store.rs、src/todo_sync/（同步引擎）、src/main.rs（啟動背景迴圈並在收工時停止）、src/settings/handlers.rs、src/settings/tests.rs。
- 前端：src/static/js/settings/todo-sync.js、src/static/css/pages.css、scripts/test-control-panel.cjs。
- 外部：每輪會呼叫運營者設定的外部 MCP 工具建立與更新項目。
- 資料庫：新增資料表；上線前備份 telebrain.db、-wal、-shm。