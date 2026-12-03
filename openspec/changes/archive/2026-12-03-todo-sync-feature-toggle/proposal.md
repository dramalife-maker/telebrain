## Why

擁有者實測外部同步：讓 AI 猜外部 MCP 工具的回傳結構（外部編號路徑、選項清單路徑）不夠可靠，例如 `fxg_notion` 的回傳包在 `result` 底下，導致建立後讀不到外部編號、選項抓不到。擁有者決定先把外部同步收成一個預設關閉的實驗功能，之後再改進。

## What Changes

- 新增設定 `features.todo_sync`（布林，預設關閉），存在 `app_settings`，設定頁新增「實驗功能」區塊放這個開關，存檔即生效、不需重啟。
- 關閉時：
  - 背景同步回合與選項抓取都不執行（進行中的回合跑完）；手動「立即同步」也不執行。
  - `/api/todo-connectors` 與 `/api/todo-sync` 底下的 API 回 HTTP 409 與「外部同步未開啟」。
  - 控制台隱藏自動化的「外部同步」項目與面板、待辦編輯器裡的連接器參數區。
  - 大腦的待辦工具不列出連接器與其參數，確認卡不顯示連接器缺參數提醒。
- 已存在的連接器、參數選項、同步對照與紀錄全部保留；重新打開後照常同步，關閉期間新增或修改的待辦會在下一輪推送。

## Non-Goals

- 不改外部同步本身的設定流程與自動設定的準確度（之後另開規格）。
- 不做通用的 feature flag 框架；「實驗功能」區塊目前只有這一個開關。
- 不刪除任何同步資料。

## Capabilities

### New Capabilities

- `todo-sync-feature-toggle`: 外部同步的總開關：設定、預設值、關閉時後端、API、控制台與大腦工具的行為，以及資料保留。

### Modified Capabilities

（無；既有外部同步需求在開關打開時照舊適用。）

## Impact

- 影響程式：domain/settings（Config 新欄位與 registry 的 `features.todo_sync`）、controllers/settings 的 DTO 與 application/settings 的 SaveConfig（缺欄位時保留原值）、services/todosync/runner.go（每輪檢查開關）、routers/console.go 或 controllers/todosync（關閉時 409）、services/mcp/todo_tools.go 與 card.go（不列連接器）、views/index.html、views/js/settings（實驗功能區塊）、views/js/schedule/automation.js、views/js/planning/todos.js。
- 資料庫：`app_settings` 多一個 key，不改結構。擁有者已知 `app_settings` 待整理。
- 升級後預設關閉：正式環境現有的 `fxg_notion` 會停止同步，直到擁有者在設定頁打開。
- 契約測試：會用到外部同步 API 的套件須先透過設定 API 打開開關。
