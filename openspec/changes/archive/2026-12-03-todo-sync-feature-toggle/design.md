## Context

外部同步由 `services/todosync/runner.go` 的迴圈定期執行（先等 5 分鐘，之後每輪 `RefreshAll` 選項、`RunOnce` 推送、重讀間隔），手動同步走 `POST /api/todo-sync/run`；待辦新增或修改本身不觸發推送。設定以 `app_settings` 一個 key 一列保存，布林設定的既有模式是 `heartbeat.enabled`：`domain/settings/registry.go` 的 `boolSetting`、Config 欄位、設定 DTO 的「有沒有帶這個欄位」判斷、SaveConfig 缺欄位保留原值、設定頁表單收集與填值。執行中的程式沒有設定變更事件，而是每輪 `Settings.Load` 重讀（心跳、收件匣都是如此）。

## Goals / Non-Goals

**Goals:**

- 一個預設關閉的開關，關閉時外部同步不跑、不可操作、不出現在控制台與大腦工具。
- 存檔即生效，不需重啟或 apply。
- 打開後完全恢復，資料不遺失。

**Non-Goals:**

- 通用 feature flag 框架、改善自動設定準確度、刪除資料。

## Decisions

### 設定 key 與位置

key 為 `features.todo_sync`，Config 新增 `Features FeaturesConfig`（`json:"features"`），欄位 `TodoSync bool`（`json:"todo_sync"`），以 `boolSetting` 註冊為一般設定（不是 `state.` 旗標）。設定 DTO 比照 `HasHeartbeat` 判斷欄位是否存在，缺欄位時保留原值。

### 後端每次使用時讀開關

不加設定變更事件：

- runner 每輪開始時讀設定，關閉就跳過 `RefreshAll` 與 `RunOnce`，仍照間隔等待下一輪；進行中的回合不中斷。
- `/api/todo-connectors`、`/api/todo-sync` 的每個請求先讀設定，關閉回 HTTP 409 `{"ok":false,"error":"外部同步未開啟"}`；放在既有 `RequireRunning` 之後，以一個中介層包住兩個路由群組。
- 連接器建立或更新觸發的 `RefreshAsync` 隨 API 被擋而不會發生。
- 大腦待辦工具（`TypeList`、確認卡的 `connectorLines`）讀設定，關閉時不帶連接器與參數資訊。

### 控制台

- 設定頁「系統」群組新增「實驗功能」區塊，checkbox「外部同步（實驗）」與一行說明「讓待辦同步到外部 MCP 服務。設定流程仍在改進，預設關閉；關閉時保留既有設定」。隨設定表單儲存。
- 控制台載入時與收到 `settings` 即時事件時，以 `GET /settings/api/config` 的 `features.todo_sync` 決定：自動化的「外部同步」項目（`data-automation="sync"`）與 `#automation-sync` 面板、待辦編輯器的連接器參數區是否顯示。關閉時若正停在外部同步面板，切回自動化的第一個項目。
- 待辦編輯器在 API 回 409 時不顯示錯誤，當作沒有連接器。

## Implementation Contract

**Behavior**

- 新安裝與升級後都是關閉；設定頁打勾存檔後，外部同步選單出現、API 可用、下一輪背景同步開始執行。
- 取消勾選存檔後，選單與待辦編輯器的參數區消失、API 回 409、背景不再呼叫外部工具；資料保留。

**Interface / data shape**

- `app_settings` key `features.todo_sync`，值 `true`／`false`（JSON），沒有列時為 `false`。
- `GET/PUT /settings/api/config` 多 `features: {todo_sync: bool}`。
- 關閉時 `/api/todo-connectors/**`、`/api/todo-sync/**`：HTTP 409，`{"ok":false,"error":"外部同步未開啟"}`。

**Failure modes**

- 讀設定失敗：runner 該輪跳過並記 log；API 回 503（沿用既有讀設定失敗的處理）。不因讀取失敗而執行同步。

**Acceptance criteria**

- 單元測試：預設為 false；存 true 後讀回 true；PUT 缺 `features` 時保留原值；runner 在關閉時不呼叫 `RefreshAll`／`RunOnce`、打開後下一輪呼叫；兩個路由群組在關閉時回 409、打開時照常；`TypeList` 與確認卡在關閉時不含連接器資訊。
- `scripts/test-views.cjs`：關閉時自動化沒有外部同步項目、待辦編輯器沒有參數區；打開後出現；設定頁實驗功能 checkbox 存檔送出 `features.todo_sync`。
- 契約測試：用到外部同步 API 的套件在開始前以設定 API 打開開關後全綠；新增一個情境斷言預設關閉時 `GET /api/todo-connectors` 回 409。

**Scope boundaries**

- In scope：設定、runner 閘門、API 閘門、大腦工具、控制台顯示、測試與文件。
- Out of scope：自動設定準確度、通用 feature flag、資料清理、`app_settings` 整理。

## Risks / Trade-offs

- [升級後擁有者現有的連接器停止同步] → 擁有者決定預設關閉；要繼續用就到設定頁打開。
- [關閉期間累積的待辦在打開後一次推送] → 符合「保留，只是暫停」的決定。
- [`app_settings` 再多一個 key] → 擁有者已知，之後整理時一併處理。
