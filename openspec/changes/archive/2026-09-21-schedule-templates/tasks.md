## 1. 資料模型：schedules 表新增 template_id 欄位

- [x] 1.1 在 `src/db/schema.sql` 的 `CREATE TABLE IF NOT EXISTS schedules` 加上 `template_id INTEGER` 欄位；`src/db/store.rs` 的 `apply_schema` 加一行 `ensure_column(pool, "schedules", "template_id", "INTEGER")` 幫既有安裝補上該欄位（決策：schedules 表新增 template_id INTEGER 欄位，不建 templates 表、不做外鍵）。驗證：新增測試 `apply_schema_對舊庫補上_template_id_欄位`（仿照既有 `apply_schema_對舊庫補上_brain_briefing_欄位` 的寫法：建一個沒有該欄位的舊庫、跑 `apply_schema`、`PRAGMA table_info(schedules)` 確認欄位存在且預設為 `NULL`），`cargo test apply_schema_對舊庫補上_template_id_欄位` 通過。
- [x] 1.2 `UserDataStore::add_schedule`（`src/db/userdata.rs`）新增最後一個參數 `template_id: Option<i64>` 並寫入 INSERT 語句；`ScheduleRow` 與 `schedule_from_row` 新增 `template_id: Option<i64>` 欄位；更新 `src/mcp/tools.rs` 裡 `schedule_add` 對 `add_schedule` 的呼叫傳入 `None`（決策：add_schedule 簽名擴充一個 template_id 參數，而非新增平行的 INSERT；對應規格 Schedule record fields and validation）。驗證：既有測試 `schedule_add_get_edit_remove_流程` 等仍全數通過（`cargo test schedule_add`），且新增測試驗證帶 `Some(template_id)` 呼叫 `add_schedule` 後、`get_schedule` 讀回的 `template_id` 與寫入值相符。
- [x] 1.3 `Store::list_all_schedules`（`src/db/store.rs`）的 SQL 與回傳的 `ScheduleSummary` 新增 `template_id: Option<i64>` 欄位；`src/settings/handlers.rs` 的 `list_schedules` handler 回傳的 JSON 物件新增 `"template_id"` 欄位（對應規格 Schedule record fields and validation：手動建立的排程 template_id 為 NULL）。驗證：既有測試 `GET /api/schedules` 相關測試（`src/settings/tests.rs`）更新後仍通過，並新增斷言確認回傳的 JSON 含 `template_id` 鍵。

## 2. 範本靜態資料模組

- [x] 2.1 新增 `src/schedule_templates.rs`，定義 `ScheduleTemplate` struct（欄位：`id: i64`、`title`、`description`、`schedule_summary`、`cron`、`is_recurring: bool`、`sphere`、`prompt`，字串欄位為 `&'static str`）與常數 `TEMPLATES: &[ScheduleTemplate] = &[]`（本次交付為空清單，範本只涵蓋 `kind='agent'` 排程，不含 agent 設定或 app_settings；決策：範本涵蓋範圍限定為 kind=agent 的 schedule、範本靜態資料以 Rust 編譯期資料表示，不進 DB、不用外部檔案；對應規格 Template catalog is compile-time static data）。驗證：新增測試 `template_ids_皆為手動指定且不重複`（掃描 `TEMPLATES`，斷言即使清單為空也能編譯執行、且若未來有項目時 id 不重複），`cargo build` 與 `cargo test schedule_templates` 通過。
- [x] 2.2 在 `src/lib.rs`（或現有模組宣告的位置）註冊 `mod schedule_templates;`，確認整個 crate 能正常編譯（`cargo build` 無錯誤）。

## 3. 套用範本邏輯與 API

- [x] 3.1 在 `src/settings/handlers.rs` 新增 `apply_schedule_template` 函式：讀取目前 `Config`（沿用 `crate::db::settings::load(store.pool())` 的既有 pattern）取得 `chat.group_id`、`chat.home_thread_id`、`scheduler.timezone`；用 `crate::schedules::next_after` 依範本 `cron`/`is_recurring` 算 `next_run`；呼叫 `UserDataStore::add_schedule` 寫入 `chat_id=group_id`、`message_thread_id=home_thread_id`、`sphere=範本sphere`、`agent_type=None`、`agent_model=None`、`template_id=Some(範本id)`（決策：套用範本時 chat/thread/sphere/agent 的決定方式；對應規格 Applying a template creates a schedule）。驗證：新增測試涵蓋「套用有效範本成功建立排程」「`home_thread_id` 為 `None` 時建立的排程 `message_thread_id` 為 `NULL`」兩個情境，`cargo test apply_schedule_template` 通過。
- [x] 3.2 `apply_schedule_template` 對「範本 id 不存在於 `TEMPLATES`」回傳 404 與錯誤訊息、對「該 `template_id` 已存在對應排程列」回傳 409、對「`next_after` 判定一次性排程已過期」回傳 400（決策：套用範本時 chat/thread/sphere/agent 的決定方式；對應規格 Applying a template creates a schedule）。驗證：新增測試分別覆蓋三種錯誤情境，斷言回傳的 HTTP status code 與 JSON `error` 訊息，`cargo test apply_schedule_template` 通過。
- [x] 3.3 新增路由 `GET /api/schedule-templates`（列出 `TEMPLATES` 並帶出每筆的 `applied` 布林值，透過查詢目前排程是否有符合的 `template_id` 算出）與 `POST /api/schedule-templates/{id}/apply`（呼叫 3.1/3.2 的邏輯），皆在 `state.store` 為 `None` 時沿用既有 pattern 回 503（決策：已套用狀態純查詢，不做歷史追蹤；對應規格 Applied status is derived, not tracked separately）。驗證：新增 axum handler 測試（比照 `src/settings/tests.rs` 既有風格）覆蓋「有排程套用過的範本 `applied=true`」「該排程被刪除後 `applied` 恢復 `false`」「setup mode 下回 503」三個情境，`cargo test schedule_templates` 通過。

## 4. 桌面 UI：範本分頁

- [x] 4.1 `src/settings/page.html` 的 `nav.tools` 新增第 8 個按鈕 `<button type="button" data-tool="template">範本</button>`，並新增對應的 `<section id="view-template" data-tool-panel="template" hidden>` 區塊；確認 `showTool('template')` 與 `/?view=template` 都能切到這個分頁（決策：桌面 UI：新增獨立 nav 分頁，卡片預設收合 prompt；對應規格 App-level tools、Desktop template browsing tool）。驗證：更新 `openspec/specs/desktop-app-shell` 對應的既有前端測試或新增一則手動驗證步驟（開啟 `/?view=template` 確認 Template 分頁為 active view），並在 PR 描述記錄手動驗證結果。
- [x] 4.2 `view-template` 區塊呼叫 `GET /api/schedule-templates` 渲染卡片列表：標題、描述、`schedule_summary`、預設收合可展開的 `prompt` 全文、套用按鈕（`applied=true` 時 disabled 顯示「已套用」，否則可點擊呼叫 `POST /api/schedule-templates/{id}/apply`）；清單為空時顯示空狀態文字而非錯誤（決策：桌面 UI：新增獨立 nav 分頁，卡片預設收合 prompt；對應規格 Desktop template browsing tool、Applying a template creates a schedule）。驗證：手動在瀏覽器開啟 `/?view=template` 確認空清單狀態正常顯示無報錯（因 `TEMPLATES` 本次為空），並記錄於 PR 描述。

## 5. 迴歸驗證

- [x] 5.1 執行完整測試套件確認沒有破壞既有行為：`cargo test`，全數通過且沒有新增的編譯警告。
- [x] 5.2 執行 `cargo clippy --all-targets -- -D warnings`（或專案既有的 lint 指令）確認新增程式碼通過既有 lint 規則。
