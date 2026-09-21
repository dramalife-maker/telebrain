## Why

自架 telebrain 的新使用者常常不知道從何開始——排程（schedule）是這個 app 最能展現「自動幫你做事」價值的功能，但要新手憑空想出一個 cron + prompt 的組合並不直覺。作者（本機使用者）想預先做好一批排程範本，讓其他自架者在桌面 app 上一鍵套用，跳過「不知道要排什麼」這一步。這次先落地框架（資料模型、套用邏輯、UI），實際範本內容之後另外新增。

## What Changes

- 新增桌面 app 獨立 nav 分頁「範本」，列出目前編譯進執行檔的範本清單（v1 為空清單，框架完成後才會有實際內容）。
- 新增 `schedule_templates` 模組：範本以 Rust 靜態資料表示（固定、手動指定、永不重用的數字 `id`），只涵蓋 `kind='agent'` 的排程範本，不涉及 agent 設定或 app_settings。
- `schedules` 表新增 `template_id INTEGER` 欄位，標記一筆排程是從哪個範本套用而來；未套用範本建立的排程此欄位為 `NULL`。
- 新增「套用範本」流程：寫入的 `chat_id`/`message_thread_id` 固定取自 `app_settings.chat_home_thread_id`（對應的 group）；`sphere` 採範本標記值；`agent_type`/`agent_model` 一律寫 `NULL`，執行時 fallback 到使用者當下的 `app_settings.brain_agent`/`brain_model`。
- 「已套用」狀態純粹以查詢 `schedules.template_id` 是否存在對應值判斷；沒有獨立的 `templates` DB 表、沒有外鍵、沒有套用歷史記錄——排程被刪除後（`schedules` 無軟刪除）狀態自動恢復為可套用。
- 套用時不額外檢查 `chat_home_thread_id` 是否設定：`None` 在既有設定語意裡就是「送到主話題（General）」的合法值，跟其他分頁一樣，只在 app 處於 setup mode（`store` 不可用）時走現有的 503 處理。

## Capabilities

### New Capabilities

- `schedule-templates`: 範本靜態資料結構、套用邏輯（寫入 schedule 並記錄 template_id）、套用狀態判斷。

### Modified Capabilities

- `schedule-management`: schedule 紀錄新增 `template_id` 欄位（nullable，標記排程來源範本）。
- `desktop-app-shell`: 左側 nav 新增「範本」工具分頁。

## Impact

- Affected specs: `schedule-templates`（新增）、`schedule-management`、`desktop-app-shell`
- Affected code:
  - New: `src/schedule_templates.rs`（範本靜態資料結構與清單、套用邏輯）
  - Modified: `src/db/schema.sql`（`schedules` 表加 `template_id INTEGER` 欄位）
  - Modified: `src/db/store.rs`（`apply_schema` 加 `ensure_column` 呼叫；`list_all_schedules`／`ScheduleSummary` 帶出 `template_id`；新增查詢已套用 template_id 集合的方法）
  - Modified: `src/db/userdata.rs`（`add_schedule`／`ScheduleRow`／`schedule_from_row` 支援 `template_id`）
  - Modified: `src/mcp/tools.rs`（呼叫端 `add_schedule` 簽名變動需同步補上 `None`）
  - Modified: `src/settings/handlers.rs`（新增範本列表與套用範本的 API route 與 handler）
  - Modified: `src/settings/page.html`（新增「範本」nav 分頁、卡片 UI、引導卡）
