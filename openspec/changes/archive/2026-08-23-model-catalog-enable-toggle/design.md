## Context

`agent_models` 表（`src/db/schema.sql`）目前欄位是 `profile, model_id, label, source, fetched_at`，主鍵 `(profile, model_id)`。兩個寫入路徑：

- `seed_models()`（`src/db/store.rs`）：每次 `Store::connect` 都會跑，先 `DELETE FROM agent_models WHERE profile='claude-code' AND source='seed'`，再整批插入內建清單。
- `refresh_cli_models()`（`src/db/store.rs`）：`GET /api/models?profile=X&refresh=1`（或快取為空時）觸發，對指定 profile 先 `DELETE ... WHERE source='cli'`，再整批插入 CLI 回傳的清單。

前端（`src/settings/page.html`）的 `populateModelSelect()` 目前呼叫 `GET /api/models?profile=X`（不帶 refresh）取得清單，填進 Agent 列表每一列的模型下拉選單。目前沒有任何 UI 可以檢視快取內容或手動觸發刷新。

## Goals / Non-Goals

**Goals:**

- 讓操作者能在設定頁看到並手動刷新每個 profile 的模型快取。
- 讓操作者能逐筆停用不想在下拉選單看到的模型，且這個狀態要撐過重播種（seeder 每次開 app 都跑）與 CLI 刷新。
- Agent 列表的模型下拉選單只列出啟用中的模型，但保留現有設定值。

**Non-Goals:**

- 不做手動新增/刪除一筆假的 model row。
- 不改變 `refresh=1` 既有「用設定檔中該 profile 實際 command」的刷新邏輯（上一輪已修好）。
- 不做整個 profile 快取的清空/刪除操作。

## Decisions

### `agent_models` 加 `enabled` 欄位

新增 `enabled INTEGER NOT NULL DEFAULT 1`。既有 DB 用現有的 `ensure_column(pool, "agent_models", "enabled", "INTEGER NOT NULL DEFAULT 1")` 模式（比照 `sessions.system_prompt`/`sessions.summary` 的 migration 路徑）加欄位，新建的 DB 則直接在 `schema.sql` 的 `CREATE TABLE` 裡帶上這個欄位，兩邊都要有（`ensure_column` 對已存在的欄位是 no-op，新舊 DB 都能安全跑）。

### seed／refresh 從「整批刪除重插」改成「保留 enabled 狀態的 upsert」

兩個函式改成同一套模式：

1. 查出該 profile（`seed_models` 固定 `claude-code` + `source='seed'`；`refresh_cli_models` 是傳入的 profile + `source='cli'`）目前所有列的 `(model_id, enabled)`。
2. 對新清單裡的每個 `model_id`：
   - 若舊資料裡已存在，`INSERT OR REPLACE` 時把 `enabled` 設回舊值（label/source/fetched_at 用新值）。
   - 若是新出現的 `model_id`，`enabled` 預設 `1`。
3. 刪除舊資料裡「不在新清單」的 `model_id`（整列砍掉，包含 enabled 狀態——CLI/內建都不再支援的模型不該留著佔用下拉選單的停用清單）。

用一個 SQL transaction 包起來（sqlx 的 `pool.begin()`），避免刪除跟插入之間被平行的 `GET /api/models` 讀到不一致的中間狀態。

### `PUT /api/models/toggle` 端點

body：`{ "profile": string, "model_id": string, "enabled": bool }`。model_id 放 body 不放路徑（避免特殊字元造成路由/編碼問題）。行為：`UPDATE agent_models SET enabled = ? WHERE profile = ? AND model_id = ?`；找不到該列回 404。回應 `{ "ok": true }` 或 404/400 的錯誤形狀，比照現有 `/api/projects/{id}` 的錯誤回應風格。

### `GET /api/models` 回應多帶 `enabled`

`ModelRow`／JSON 序列化都加上這個布林欄位，其餘行為（`refresh=1`、`notice`、cache-empty 觸發刷新）不變。

### 前端「模型清單」區塊

在 `#view-settings` 的 Agent 分類（`data-section-panel="agents"`）最上方、`#agent-rows` 之前，插入一個新的 `<div id="model-catalog">` 區塊：固定渲染 4 張卡片（`claude-code`/`cursor`/`kiro`/`codex`）。每張卡片：

- 標題（profile 名稱）。
- `cursor`/`kiro`/`codex`：一個「刷新」按鈕，`onclick` 打 `GET /api/models?profile=X&refresh=1`，按下後 disable + 文字改「刷新中…」；回應後不論成功失敗都 re-enable 按鈕；成功則整批替換該卡片的清單顯示，失敗（`ok:false` 或 network error）則保留舊清單並在卡片內顯示錯誤文字（用 `notice` 或 `error` 欄位）。
- `claude-code`：無按鈕，Agent 分類渲染時（`showTool('settings')` 進 agents section 時，或更精確地綁在 `showSection('agents')`）自動打一次 `GET /api/models?profile=claude-code`（不帶 refresh）。
- 清單內容：`<table>`，欄位 `model id / label / 來源 badge / 啟用 checkbox`；checkbox `onchange` 打 `PUT /api/models/toggle`，成功後更新該列狀態、失敗則還原 checkbox 並提示錯誤。停用列整行加一個 CSS class（灰階/劃線），但不隱藏。
- `cursor`/`kiro`/`codex` 卡片初始（尚未按刷新前）顯示「尚未載入，按刷新查看目前快取」之類的空狀態文字，不主動打 API。

### `populateModelSelect` 只列出啟用模型

`fetchModels()` 回傳的 `models` 陣列本來就含 `enabled`；`populateModelSelect()` 在組 `<option>` 時改成 `models.filter(m => m.enabled)`，但保留原本「currentValue 不在清單裡就額外加一個 option」的邏輯不變——這樣一個已停用的目前值一樣會被當成「不在（過濾後的）清單裡」而補上，效果自然符合「保留現有設定值」的要求，不需要額外分支。

## Implementation Contract

**Behavior**

- `agent_models` 表新增 `enabled` 欄位，預設啟用（`1`）。
- 重新播種（claude-code 開 app 時）與 CLI 刷新（cursor/kiro/codex 按刷新或快取為空時）都保留既有 `model_id` 的 `enabled` 狀態；清單裡消失的 `model_id` 整列刪除。
- `GET /api/models?profile=X` 回應的每筆模型物件含 `enabled` 布林欄位。
- `PUT /api/models/toggle`，body `{ profile, model_id, enabled }`：更新指定列的 `enabled`；找不到該 `(profile, model_id)` 回 404。
- 設定頁 Agent 分類新增「模型清單」區塊：4 個 profile 固定顯示；claude-code 無按鈕、常駐載入；cursor/kiro/codex 各一個「刷新」按鈕，初始空白，按下才載入（`refresh=1`）；每個 profile 的清單顯示 id/label/來源/啟用 checkbox，checkbox 即時呼叫 toggle 端點；停用項目仍顯示、不隱藏。
- Agent 列表每一列的模型下拉選單只列出 `enabled=true` 的模型，但目前已選值（即使停用）仍在選單中。

**Interface / 資料形狀**

- `agent_models(profile TEXT, model_id TEXT, label TEXT, source TEXT, fetched_at TEXT, enabled INTEGER NOT NULL DEFAULT 1)`，主鍵不變 `(profile, model_id)`。
- `Store::list_models(profile) -> Vec<ModelRow>`，`ModelRow` 新增 `pub enabled: bool` 欄位。
- `Store::set_model_enabled(profile: &str, model_id: &str, enabled: bool) -> sqlx::Result<bool>`（回傳是否真的有列被更新，供 handler 判斷 404）。
- `GET /api/models` 回應的 `models[i]` 物件新增 `"enabled": bool`。
- `PUT /api/models/toggle` request body：`{ "profile": string, "model_id": string, "enabled": bool }`；成功回應 `{ "ok": true }`；找不到列回 404 `{ "ok": false, "error": "..." }`。

**失敗模式**

- 刷新 CLI 清單失敗（spawn 失敗／parse 失敗）：沿用現有行為，`notice` 帶錯誤文字，快取（含 enabled 狀態）不變。前端刷新按鈕失敗時同樣不清空清單、顯示錯誤文字。
- toggle 對不存在的 `(profile, model_id)`：回 404，前端還原 checkbox 視覺狀態並提示錯誤，不視為致命錯誤。
- store 未就緒（`state.store` 為 `None`）：`PUT /api/models/toggle` 與 `GET /api/models` 都回 503，比照現有 `/api/projects`、`/api/sessions` 的模式。

**驗收標準**

- `cargo test --lib settings::` 全過，且新增測試涵蓋：schema 有 `enabled` 欄位且預設 true；`refresh_cli_models` 重跑時保留舊 `enabled`、清除消失的 `model_id`；`seed_models` 重跑時保留舊 `enabled`；`PUT /api/models/toggle` 成功案例與 404 案例；`GET /api/models` 回應含 `enabled`。
- `page.html` 相關字串斷言測試（比照現有 `page_html_*` 系列）：Agent 分類含模型清單區塊的關鍵字（例如 profile 卡片標記、刷新按鈕、toggle 呼叫）、`populateModelSelect` 的檔案內容含 `.filter(` 搭配 `enabled` 的邏輯。
- 手動：桌面 app 重建後，Agent 分類能看到 4 個 profile 卡片；對 cursor/kiro/codex 按刷新能看到清單並可勾選停用；停用後對應的 Agent 列表下拉選單看不到該模型，但原本已選中的舊值仍在選單裡。

**範圍邊界**

- In scope：schema migration、`Store` 的 upsert-preserve 邏輯、`PUT /api/models/toggle`、`GET /api/models` 回應擴充、Agent 分類新 UI 區塊、既有下拉選單過濾邏輯。
- Out of scope：手動新增/刪除 model row、刪除整個 profile 快取、改變 `refresh=1` 的 command 解析邏輯（沿用上一輪已修正的行為）。

## Risks / Trade-offs

- [風險] upsert-preserve 邏輯要在 seed 與 refresh 兩處各實作一次，容易漏掉某個分支（例如忘記刪除消失的 model_id）→ 緩解：抽成同一個共用的 private helper（例如 `replace_models_preserving_enabled(pool, profile, source, new_rows)`），seed 跟 refresh 都呼叫它，只是 `source` 參數不同。
- [風險] transaction 包住刪除+插入，若中途失敗（例如某筆 insert 因欄位驗證失敗）需確保 rollback，不留半套資料 → 緩解：sqlx transaction 預設沒 commit 就 drop 會自動 rollback，函式簽名回傳 `sqlx::Result` 讓呼叫端在錯誤時直接短路。
- [風險] 前端「刷新失敗保留舊清單」若請求本身連 JSON 都解不開（network error）需要跟「後端回 ok:false」區分處理，避免忘記其中一種情境 → 緩解：`fetch` 包 try/catch，catch 區塊跟 `!body.ok` 走同一個「顯示錯誤、保留舊清單」的分支。

## Migration Plan

- Schema migration 是 additive（新欄位有 default），既有安裝直接升級即可，不需要額外的資料搬遷或回滾腳本。
- 沒有需要停機或人工介入的步驟；下一次桌面 app 啟動時 `ensure_column` 會自動補欄位。
