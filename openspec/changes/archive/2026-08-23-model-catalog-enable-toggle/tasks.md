## 1. Schema 與快取寫入邏輯

- [x] 1.1 寫失敗測試：`schema.sql` 新建的 `agent_models` 含 `enabled` 欄位、新插入列預設 `enabled = true`（Requirement「SQLite caches profile model lists」；Decision「`agent_models` 加 `enabled` 欄位」）。驗證：新測試在改動前失敗（`cargo test --lib db::store`）。
- [x] 1.2 在 `schema.sql` 的 `CREATE TABLE agent_models` 加上 `enabled INTEGER NOT NULL DEFAULT 1`，並在既有的 `ensure_column` migration 呼叫序列中加一行對舊 DB 補這個欄位。驗證：1.1 通過；既有 DB（無此欄位）連線不報錯。
- [x] 1.3 寫失敗測試：`seed_models` 重跑時，既有 seed 列的 `enabled` 狀態不被重設，新出現的 model_id 預設 `enabled = true`，built-in 清單裡消失的 model_id 整列刪除；`refresh_cli_models` 對同一個 profile 有相同行為（Requirement「SQLite caches profile model lists」；Decision「seed／refresh 從「整批刪除重插」改成「保留 enabled 狀態的 upsert」」）。驗證：新測試在改動前失敗。
- [x] 1.4 抽出共用的 `replace_models_preserving_enabled(pool, profile, source, new_rows)` helper（在一個 transaction 內：查現有 `(model_id, enabled)`、upsert 新清單並帶回舊 `enabled`、刪除新清單裡沒有的舊 model_id），讓 `seed_models` 與 `refresh_cli_models` 都改呼叫它。驗證：1.3 通過。
- [x] 1.5 `ModelRow` 與 `Store::list_models` 回傳值新增 `pub enabled: bool` 欄位，讀值來自 `agent_models.enabled`。驗證：`cargo test --lib db::store` 全過。
- [x] 1.6 新增 `Store::set_model_enabled(profile, model_id, enabled) -> sqlx::Result<bool>`，回傳是否真的更新到一列；寫測試涵蓋命中與未命中兩種情況。驗證：新測試通過。

## 2. REST API：模型清單帶 enabled、新增 toggle 端點

- [x] 2.1 寫失敗測試：`GET /api/models?profile=claude-code` 回應的每個 model 物件含 `enabled` 欄位且為布林值（Requirement「Model list API is loopback REST」）。驗證：`cargo test --lib settings::` 該測試在改動前失敗。
- [x] 2.2 `handlers.rs` 的 `get_models` 序列化多帶 `enabled`（Decision「`GET /api/models` 回應多帶 `enabled`」）。驗證：2.1 通過。
- [x] 2.3 寫失敗測試：`PUT /api/models/toggle` 帶 `{ profile, model_id, enabled }` 對已存在的列成功更新並回 `{ ok: true }`；對不存在的 `(profile, model_id)` 回 404；無 store 回 503（Requirement「Per-model enable/disable toggle」；Decision「`PUT /api/models/toggle` 端點」）。驗證：新測試在改動前失敗（路由不存在）。
- [x] 2.4 在 `router()` 掛 `PUT /api/models/toggle`（Decision「`PUT /api/models/toggle` 端點」），handler 呼叫 `Store::set_model_enabled`，依回傳值決定 200/404，無 store 回 503。驗證：2.3 通過，且 `cargo build --lib` 無警告。

## 3. 前端：Agent 分類新增「模型清單」區塊

- [x] 3.1 寫失敗測試：`PAGE_HTML` 在 Agent 分類（`data-section-panel="agents"`）裡含模型清單區塊的標記，四個 profile（`claude-code`/`cursor`/`kiro`/`codex`）都有對應卡片，`cursor`/`kiro`/`codex` 各自有一個呼叫 `refresh=1` 的刷新控制，`claude-code` 沒有刷新控制（Requirement「Model catalog view in Agent section」；Decision「前端「模型清單」區塊」）。驗證：新測試在改動前失敗（比照現有 `page_html_*` 系列，用字串／位置斷言）。
- [x] 3.2 在 `page.html` 的 agents section、`#agent-rows` 之前加入 `#model-catalog` 區塊 HTML：四張卡片，`claude-code` 無按鈕，其餘三個各一個刷新按鈕，每張卡片下方是一個清單容器與空狀態文字。驗證：3.1 通過。
- [x] 3.3 加入 JS：`claude-code` 卡片在 Agent 分類啟用時自動打 `GET /api/models?profile=claude-code`（不帶 refresh）並渲染清單；`cursor`/`kiro`/`codex` 卡片初始空白，點擊刷新按鈕才打 `GET /api/models?profile=<name>&refresh=1`，按鈕在請求期間 disable 並顯示 loading 文字。驗證：手動在瀏覽器開發模式下操作觀察行為（見 `spectra-apply` 的 smoke test 步驟）；並新增 `page_html_*` 字串斷言確認對應 JS 函式與 API 呼叫存在。
- [x] 3.4 加入清單渲染邏輯：每個 profile 的清單以表格呈現 `model id / label / 來源 badge / 啟用 checkbox`，`enabled=false` 的列仍顯示但加上停用樣式（不隱藏）；刷新失敗時保留刷新前的清單內容並顯示錯誤文字，不清空清單。驗證：新增 `page_html_*` 斷言確認停用樣式 class 與錯誤顯示邏輯存在於產出的 HTML/JS。
- [x] 3.5 checkbox 變動時呼叫 `PUT /api/models/toggle`；失敗時把 checkbox 還原成切換前的狀態並顯示錯誤。驗證：新增 `page_html_*` 斷言確認呼叫 `/api/models/toggle` 與還原邏輯存在。

## 4. 前端：Agent 下拉選單過濾停用模型

- [x] 4.1 寫失敗測試：`populateModelSelect` 對應的 JS 邏輯只把 `enabled=true` 的模型組進下拉選單選項，但目前已選值（即使該模型 `enabled=false`）仍會出現在選單裡（Requirement「Model fields use the cached profile list」；Decision「`populateModelSelect` 只列出啟用模型」）。驗證：新增 `page_html_*` 斷言，改動前失敗。
- [x] 4.2 修改 `populateModelSelect`：組選項前先 `models.filter(m => m.enabled)`，其餘「currentValue 不在清單裡就額外補一個 option」邏輯不變。驗證：4.1 通過。

## 5. 收尾驗證

- [x] 5.1 `cargo build --lib` 無錯誤無新警告，`cargo test --lib` 全數通過（涵蓋本次新增的所有測試）。驗證：指令輸出。
- [x] 5.2 手動 smoke test：重建桌面 app 後開啟 Agent 分類，確認四張 profile 卡片存在、`claude-code` 自動顯示清單、對 `kiro`（或任一可用 CLI）按刷新能看到清單、勾掉一個模型後對應 agent row 的下拉選單看不到它、但已選中的舊值仍在選單中。驗證：操作紀錄／截圖或口頭確認。
