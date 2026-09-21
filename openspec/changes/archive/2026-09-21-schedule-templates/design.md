## Context

自架 telebrain 的使用者目前要建立排程只能自己想 cron + prompt 的組合，桌面 app 的排程分頁（`src/settings/page.html` 的 `view-schedule`）只有「手動新增」路徑。這個變更要新增一個「範本」分頁，讓使用者從預先做好的排程範本一鍵套用。這次只做框架：資料模型、套用邏輯、UI 骨架；不含任何實際範本內容（`TEMPLATES` 清單留空）。

現有相關程式碼：
- `src/db/schema.sql`：`schedules` 表定義（`chat_id`/`sphere` 為 NOT NULL，`agent_type`/`agent_model` 為自由文字、無外鍵）。
- `src/db/store.rs`：`apply_schema`（既有 `ensure_column` 遞增式欄位遷移模式）、`Store::list_all_schedules`（desktop 排程列表查詢，join `projects`）。
- `src/db/userdata.rs`：`UserDataStore::add_schedule`（實際 INSERT INTO schedules 的地方，MCP 的 `schedule_add` 與 desktop 的 `update_schedule` 都經過這層）、`ScheduleRow`/`schedule_from_row`。
- `src/mcp/tools.rs`：MCP `schedule_add` 呼叫 `UserDataStore::add_schedule`，用 `crate::schedules::next_after` 算 `next_run`。
- `src/settings/handlers.rs`：`SettingsState.store: Option<Arc<Store>>` 為 `None` 時所有需要 DB 的 API 一律回 503（setup mode）；`update_schedule` handler 示範了「用 `crate::db::settings::load(store.pool())` 讀目前 `Config`」的既有 pattern。
- `src/settings/page.html`：`nav.tools` 目前有 7 個 `data-tool` 分頁（status/logs/memory/project/session/schedule/settings）。

## Goals / Non-Goals

**Goals:**

- 定義範本的靜態資料結構（Rust 編譯期資料），v1 清單為空。
- `schedules` 表新增 `template_id` 欄位，讓一筆排程可回溯是從哪個範本套用而來。
- 提供「套用範本」的 API 與桌面 UI，寫入邏輯正確 fallback `agent_type`/`agent_model`/`chat_id`/`message_thread_id`/`sphere`。
- 「已套用」狀態純查詢 `schedules.template_id`，不建立額外的歷史表。
- 新增獨立 nav 分頁「範本」，卡片顯示標題、描述、白話排程時間、可展開的 prompt 全文。

**Non-Goals:**

- 不做任何實際範本內容（prompt 文案、cron 排程等）——`TEMPLATES` 清單本次交付為空陣列。
- 不涵蓋 `kind='static'` 範本。
- 不做範本市場（上架、版本、相依管理、第三方分享）。
- 不做套用時的 chat/thread 挑選器；不做套用歷史追蹤；不建立獨立 `templates` DB 表或外鍵。
- 不做「home thread 未設定」的額外引導卡——`home_thread_id=None` 是既有設定語意裡的合法值（送到 General 話題），套用範本沿用其他分頁既有的「`store` 為 `None` 時回 503」處理，不另外判斷。

## Decisions

### 範本涵蓋範圍限定為 kind=agent 的 schedule

範本只描述一筆 `kind='agent'` 的排程（title/description/cron/is_recurring/sphere/prompt），不含 agent 設定（`agents` 表）或 `app_settings`。理由：`agents` 表的 `command`/`args_json` 與使用者機器上安裝的 CLI 高度相關，範本硬塞容易裝不起來；`app_settings` 是全域單例，套用範本覆蓋別人的全域設定風險過高。

### 範本靜態資料以 Rust 編譯期資料表示，不進 DB、不用外部檔案

新增 `src/schedule_templates.rs`，定義一個 `ScheduleTemplate` struct，欄位包含：`id`（i64）、`title`、`description`、`schedule_summary`（白話排程時間說明）、`cron`、`is_recurring`、`sphere`、`prompt`。對外提供一個常數清單 `TEMPLATES`，本次交付為空陣列。

`id` 由作者手動指定，一旦指定永不重用、不由陣列 index 推導（避免日後調整排列順序導致 id 飄移）。`schedule_summary` 是作者手寫的白話說明（例如「每天早上 8:00」），不透過 cron 表達式即時運算產生人類可讀文字——因為這次不含任何實際範本，沒有必要為此新增 cron 人類化的運算邏輯；範本作者本來就得手寫 cron 表達式，一併手寫白話說明的成本可忽略。

拒絕的替代方案：
- DB templates 表（鏡像儲存）：會造成範本內容有兩份 source of truth（編譯進去的 Rust 資料 vs DB row），改範本內容要嘛忘記同步、要嘛要多寫 migration。
- 執行檔旁的獨立 JSON 檔：多一個「檔案被誤刪、搬移」的失敗點，且此專案已經放棄 config.example.yaml 這種外部檔案模式。

### schedules 表新增 template_id INTEGER 欄位，不建 templates 表、不做外鍵

template_id 的合法值來自 schedule_templates 模組裡手動指定的 id，不對任何 DB 表做外鍵約束——因為範本本體不在 DB 裡，外鍵只會製造一份要手動同步的影子資料。合法性檢查在套用時於應用層完成（查 TEMPLATES 是否存在該 id），不是 DB 層的參照完整性。

沿用既有的遞增式欄位遷移模式（`src/db/store.rs` 的 `ensure_column`）：`schema.sql` 的 `CREATE TABLE IF NOT EXISTS schedules` 直接加上 `template_id INTEGER`（新安裝），`apply_schema` 加一行呼叫 `ensure_column` 幫舊安裝補上該欄位（既有安裝升級）。

### add_schedule 簽名擴充一個 template_id 參數，而非新增平行的 INSERT

`UserDataStore::add_schedule` 是唯一寫入 schedules 表新列的地方（MCP schedule_add 與 desktop 套用範本都經過它）。新增一個 `template_id: Option<i64>` 參數並更新所有呼叫端（`src/mcp/tools.rs` 的 schedule_add 傳 `None`；新的套用範本邏輯傳 `Some(id)`），避免出現第二條各自維護欄位順序的 INSERT 語句。`ScheduleRow`、`schedule_from_row`、`Store::list_all_schedules`、`ScheduleSummary` 一併帶出 template_id，供「已套用」查詢使用。

### 套用範本時 chat/thread/sphere/agent 的決定方式

- `chat_id` 固定為目前 `Config.chat.group_id`（轉字串）；`message_thread_id` 固定為 `Config.chat.home_thread_id`（`None` 就是 `NULL`，代表 General）。不跳選擇器：套用後排程本來就會出現在既有的「排程」分頁，使用者原本就會的編輯流程可以直接改 chat/thread。
- `sphere` 直接取範本的 sphere 欄位。
- `agent_type`/`agent_model` 一律寫 `NULL`；排程觸發時，執行路徑（既有的「agent 型排程用 agent_type/agent_model 派工」邏輯）在這兩欄為 NULL 時已經隱含要 fallback 到目前的 `Config.brain.agent`/`Config.brain.model`——套用範本這一步只需要保證寫入值是 NULL，不需要在套用當下另外查詢、複製使用者當前的 agent/model（後續改了預設 agent，範本建立的排程會自動跟著新的預設走，而不是凍結在套用當下的舊值，這正是 fallback 語意本身而非額外行為）。
- `next_run` 用既有的 `crate::schedules::next_after(is_recurring, cron, timezone, now)` 計算，timezone 取自 `Config.scheduler.timezone`。範本的 cron 若已經過期（一次性排程排在過去），套用回傳錯誤，不寫入。

### 已套用狀態純查詢，不做歷史追蹤

判斷「範本 X 是否已套用」＝查詢是否存在一筆 `schedules.template_id = X` 的紀錄。這筆排程被使用者刪除後（schedules 沒有軟刪除欄位，現有的 cancel_schedule 只會把 status 設成 done，真正的 DELETE 目前沒有對應 API——套用範本框架不新增刪除 API，沿用現有排程管理），只要那筆列真的不存在即代表「未套用」。因此不需要 templates 歷史表，也不需要在 schedules 之外另記一筆「套用過」的旗標。

### 桌面 UI：新增獨立 nav 分頁，卡片預設收合 prompt

`src/settings/page.html` 的 `nav.tools` 新增第 8 個分頁按鈕（`data-tool="template"`，標籤「範本」），對應一個新的 `data-tool-panel="template"` 區塊。每個範本卡片顯示：標題、描述、schedule_summary（白話排程時間）、一個可展開/收合的區塊顯示 prompt 全文（預設收合）、套用按鈕。套用按鈕在對應 template_id 已存在於目前排程清單時顯示為 disabled 的「已套用」狀態，否則為可點擊的「套用」。

## Implementation Contract

**行為**：使用者打開桌面 app 的「範本」分頁，看到範本卡片列表（v1 因 TEMPLATES 為空陣列而顯示空清單，這是預期行為，不是錯誤狀態）。點擊「套用」會在「排程」分頁新增一筆對應的排程，並讓該範本卡片的按鈕變成 disabled 的「已套用」。若之後該筆排程被刪除，「套用」按鈕恢復可點擊。

**介面／資料形狀**：

- `src/schedule_templates.rs`：`ScheduleTemplate` struct 含欄位 id（i64）、title、description、schedule_summary、cron、is_recurring、sphere、prompt（皆為 `&'static str`，除 id 為 i64、is_recurring 為 bool）；常數 `TEMPLATES: &[ScheduleTemplate]`（本次為空）。
- `UserDataStore::add_schedule` 新增最後一個參數 `template_id: Option<i64>`；`ScheduleRow` 新增欄位 `template_id: Option<i64>`。
- `Store::list_all_schedules` 回傳的 `ScheduleSummary` 新增欄位 `template_id: Option<i64>`。
- 新增 API：`GET /api/schedule-templates` 回傳 JSON，包含一個 templates 陣列，每個元素含 id、title、description、schedule_summary、prompt、sphere、applied（布林值，由後端比對目前 schedules.template_id 是否存在該值算出）。
- 新增 API：`POST /api/schedule-templates/{id}/apply`：
  - 成功回傳 200 與新建立的 schedule id。
  - id 不在 TEMPLATES 裡回 404 與錯誤訊息「找不到範本」。
  - 已套用過（schedules.template_id = id 已有列）回 409 與錯誤訊息「這個範本已經套用過了」。
  - next_after 判定排程已過期回 400 與對應錯誤訊息。
  - state.store 為 None（setup mode）沿用既有 pattern 回 503。

**失敗模式**：套用失敗一律回傳結構化 JSON 錯誤（含 ok:false 與 error 訊息欄位），不靜默失敗；TEMPLATES 為空清單時前端顯示空狀態文字，不是錯誤。

**驗收標準**：
- cargo test 涵蓋：ensure_column 對舊庫補上 template_id 欄位的遷移測試（比照既有「apply_schema 對舊庫補上 brain_briefing 欄位」的測試模式）；add_schedule 帶 template_id 後 get_schedule／list_schedules 能讀回；POST /api/schedule-templates/{id}/apply 對「找不到範本」「已套用過」「過期 cron」三種錯誤情況的 handler 測試（比照 src/settings/tests.rs 既有的 axum handler 測試風格）。
- 手動驗證：桌面 app 開啟「範本」分頁顯示空清單（因為 TEMPLATES 為空），不報錯、不崩潰。

**範圍邊界**：
- 範圍內：schedules 表 migration、schedule_templates 模組框架、套用邏輯、新 API route、新 nav 分頁與卡片 UI（含 disabled/enabled 狀態切換）、空清單狀態的正確呈現。
- 範圍外：任何實際範本內容；kind='static' 範本；templates DB 表或外鍵；套用歷史追蹤；home-thread 引導卡；chat/thread 挑選器 UI。

## Risks / Trade-offs

- [範本內容跟程式碼綁死，改文案要重新編譯發版] → 這是本次設計刻意接受的取捨（見「範本靜態資料」決策的拒絕替代方案），因為只有作者本人會產生範本內容，不需要動態更新機制。
- [agent_type/agent_model 一律 NULL 代表範本無法指定「這個任務特別適合用某個較強的 model」] → 若日後有需求，可以再另外設計「範本可選填建議 model，套用時提示但不強制」，本次先不做（v1 沒有實際範本內容，尚無法驗證這個需求是否成立）。
- [template_id 未做外鍵，若未來範本被下架但 DB 裡還有 template_id 指向已移除的 id] → 這種排程仍是完全正常可運作的排程（template_id 只影響「已套用」狀態顯示），只是套用範本頁籤查不到對應的範本標題可顯示；不影響排程本身的執行。

## Migration Plan

新裝：schema.sql 直接含 template_id 欄位。既有安裝：apply_schema 啟動時透過 ensure_column 補上該欄位，預設值為 NULL（既有排程自動視為「非範本套用」），不需要資料回填、無回滾疑慮（新增 nullable 欄位可安全忽略）。
