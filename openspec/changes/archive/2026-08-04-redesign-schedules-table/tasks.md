## 1. Schema：重建 schedules 表

- [x] 1.1 改寫 `src/telebrain/db/schema.sql`，`DROP TABLE IF EXISTS schedules` 後以新欄位建表（`title/kind/prompt/cron/is_recurring/next_run/status/chat_id/message_thread_id/sphere/project_id/agent_type/agent_model/created_at`，含 `kind`/`sphere`/`status` 的 CHECK constraint，落實設計決策「sphere 為固定 enum，project_id 為 nullable FK」），移除 `runs` 表對 `source='schedule'` 的 CHECK 分支（收斂為只允許 `'chat'`，落實設計決策「拿掉排程觸發的 runs 記錄，改為無狀態執行 + 直接通知」）；驗證：以乾淨 DB 檔案跑 `python -c "from telebrain.db... "` 或現有的 schema 初始化測試載入 schema.sql 不噴錯，且 `PRAGMA table_info(schedules)` 顯示新欄位集合、`INSERT INTO runs (source=...) VALUES ('schedule', ...)` 因 CHECK constraint 失敗
- [x] 1.2 更新 `src/telebrain/db/schema.sql` 的 `idx_schedules_due` index，改成建立在 `(next_run) WHERE status = 'active'`（對應 Schedule record fields and validation 需求的欄位重命名）；驗證：`EXPLAIN QUERY PLAN SELECT * FROM schedules WHERE status='active' AND next_run IS NOT NULL` 使用該 index

## 2. 時間計算：schedules.py 改用具名欄位與全域時區

- [x] 2.1 在 `src/telebrain/config.py` 的 `SchedulerConfig` 新增全域時區欄位（預設 `Asia/Taipei`），供 `next_after()` 取代原本每筆排程各自的 `timezone` 參數；驗證：新增/擴充 `tests/test_schedules.py` 案例，確認 `SchedulerConfig().timezone == "Asia/Taipei"` 且可由設定檔覆蓋
- [x] 2.2 改寫 `src/telebrain/schedules.py::next_after()` 簽章為 `next_after(is_recurring: bool, cron: str, timezone: str, after: datetime | None = None)`，`is_recurring=True` 時把 `cron` 當 cron 運算式解析，`is_recurring=False` 時把 `cron` 當 once 的本地時間 ISO 字串解析（沿用既有 `_parse_once` 對無 tzinfo 字串的解讀邏輯，落實設計決策「cron 欄位身兼 recurring 與 once 兩種語意，靠 is_recurring 判斷怎麼解讀」），實現 spec `Recurring schedule next-run computation` 與 `One-time schedule next-run computation and expiry` 兩個需求；驗證：`tests/test_schedules.py` 涵蓋（a）recurring cron 算出下一次時間並轉為 UTC 字串，（b）once 字串在參考時間之後回傳 UTC 字串，（c）once 字串在參考時間之前或等於回傳 `None`
- [x] 2.3 移除 `src/telebrain/schedules.py` 裡舊的 `TRIGGER_TYPES`/`trigger_type` 相關程式碼與型別；驗證：`tests/test_schedules.py` 全數改用新簽章呼叫，不再有測試引用 `trigger_type`

## 3. 排程觸發與執行：scheduler.py 無狀態化

- [x] 3.1 改寫 `src/telebrain/scheduler.py` 輪詢邏輯，讀取 `next_run`（原 `next_run_at`）與 `status='active'`（原 `enabled=1`）判斷到期排程，實現 spec `Schedule lifecycle status transitions` 需求裡「recurring 排程失敗不自動轉態」的部分；驗證：`tests/test_scheduler.py` 新增案例，確認輪詢只挑出 `status='active'` 且 `next_run` 已到期的排程列
- [x] 3.2 在 `scheduler.py` 實作 `kind='static'` 觸發路徑：直接把 `prompt` 內容原封不動發送到該筆排程的 `chat_id`/`message_thread_id`，不呼叫任何 agent，落實設計決策「kind 欄位取代 action_type，prompt 取代 action_payload」，實現 spec `Static schedule triggers send prompt content verbatim` 需求；驗證：`tests/test_scheduler.py` 案例 mock 發送介面，斷言呼叫參數等於 `prompt` 原文且未觸發 agent 執行路徑
- [x] 3.3 在 `scheduler.py` 實作 `kind='agent'` 觸發路徑（落實設計決策「kind 欄位取代 action_type，prompt 取代 action_payload」與「agent_type 對應 catalog key，而非 AgentConfig.profile」）：以 `agent_type` 查 `config.agents` catalog 取得 `command/args/profile`，`agent_model` 非 NULL 時覆蓋 catalog 的 `model`，執行時套用既有 bypass permission 執行參數（落實設計決策「排程觸發的 agent 執行固定套用 bypass permission args」），結果發送到 `chat_id`/`message_thread_id`，且不建立任何 `resume_session_id`／不接續前次 session，實現 spec `Agent schedule triggers execute via the catalog agent` 與 `Schedule triggers do not persist run records or resumable sessions` 兩個需求；驗證：`tests/test_scheduler.py` 案例分別覆蓋「有 `agent_model` 覆蓋」與「無覆蓋吃 catalog 預設」兩種情況，並斷言同一 schedule 連續兩次觸發之間沒有共享的 session id、且未寫入 `runs` 表
- [x] 3.4 在 `scheduler.py` 觸發流程外層加入例外捕捉，把 `static`/`agent` 執行時拋出的例外轉成失敗通知發送到 `chat_id`/`message_thread_id`（訊息需標明是哪個排程失敗），實現 spec `Schedule trigger failures are reported via chat, not silently persisted` 需求；驗證：`tests/test_scheduler.py` 案例讓 agent 執行 mock 拋出例外，斷言發送介面收到含排程識別資訊的失敗通知，且沒有因例外而中斷其餘排程的輪詢
- [x] 3.5 在 `scheduler.py` 觸發後更新排程狀態（落實設計決策「status 兩態（active/done），無 pause」）：`is_recurring=True` 呼叫新版 `next_after()` 更新 `next_run`；`is_recurring=False` 觸發後（無論成功失敗）把 `status` 設為 `'done'`，實現 spec `Schedule lifecycle status transitions` 需求裡 one-time 排程自動轉態的部分；驗證：`tests/test_scheduler.py` 案例覆蓋 once 排程觸發失敗後 `status` 仍變成 `'done'`，以及 recurring 排程觸發失敗後 `status` 維持 `'active'`

## 4. Store 層：CRUD 改用新欄位

- [x] 4.1 改寫 `src/telebrain/db/store.py` 的 `due_schedules()`、`set_next_run()`、`disable_schedule()`（或視 4.2 新增的取消函式取代 `disable_schedule`）以對應新欄位名（`next_run`/`status`）；移除 `add_run()` 對 `schedule_id` 參數的呼叫路徑中屬於排程觸發的分支（排程觸發不再建立 `runs` 記錄）；驗證：既有 `store.py` 相關單元測試（若無則新增）確認 `due_schedules()` 只回傳 `status='active'` 且 `next_run` 不為 NULL 且已到期的列
- [x] 4.2 改寫 `src/telebrain/db/userdata.py` 的 `add_schedule()` 簽章與 SQL，接受新欄位（`title/kind/prompt/cron/is_recurring/chat_id/message_thread_id/sphere/project_id/agent_type/agent_model`），移除 `todo_id` 參數；新增取消排程的方法（把 `status` 設為 `'done'`，取代 `remove_schedule` 的硬刪除語意，或視需要保留 `remove_schedule` 作為刪除、另外新增 cancel 作為軟取消），實現 spec `Schedule record fields and validation` 需求；驗證：`tests/test_mcp_tools.py`（或新增 `db` 層測試）確認 `add_schedule()` 寫入的欄位與傳入參數一致，`todo_id` 參數已不存在

## 5. MCP tools：建排程參數與驗證

- [x] 5.1 改寫 `src/telebrain/mcp/tools.py::schedule_add()` 參數對齊新欄位，並在寫入前執行應用層驗證：`kind='static'` 時拒絕非 NULL 的 `agent_type`/`agent_model`/`project_id`，`kind='agent'` 時要求 `agent_type` 非 NULL 且存在於當前載入的 `config.agents` catalog，實現 spec `Schedule record fields and validation` 需求的三個 scenario；驗證：`tests/test_mcp_tools.py` 新增三個案例——`kind=static` 帶 `agent_type` 應回傳驗證錯誤訊息、`kind=agent` 帶不存在的 `agent_type` 應回傳驗證錯誤訊息、`kind=agent` 帶合法 `agent_type` 應成功建立並回傳排程編號
- [x] 5.2 改寫 `src/telebrain/mcp/tools.py::schedule_list()`/`_schedule_line()` 輸出格式對齊新欄位（顯示 `title`/`kind`/`status`/`sphere` 等使用者關心的資訊，不再顯示 `todo_id`）；驗證：`tests/test_mcp_tools.py` 案例確認 `schedule_list()` 輸出包含新欄位資訊且不含 `todo_id` 字樣
- [x] 5.3 新增/改寫 `schedule_remove()` 或新增 `schedule_cancel()` 對應 spec `Schedule lifecycle status transitions` 裡「使用者主動取消進入 done」的行為；驗證：`tests/test_mcp_tools.py` 案例確認呼叫後該排程 `status` 變為 `'done'`（或依 4.2 決定的刪除/取消分工調整驗證斷言）

## 6. 移除 runs 對排程觸發的依賴

- [x] 6.1 檢視並移除 `src/telebrain/brain.py`、`src/telebrain/executor.py` 中處理 `runs.source='schedule'` 或依賴排程觸發建立 run 記錄的分支，確認排程觸發完全繞過這兩個模組原本為 chat 觸發設計的 run 生命週期管理（interactive 徵詢、resume session）；驗證：`tests/test_brain.py`/`tests/test_executor.py` 中若有涵蓋 schedule-sourced run 的既有測試案例，改為斷言排程觸發不再經過這條路徑，或確認移除後全部既有測試仍為綠燈

## 7. 文件同步

- [x] 7.1 更新 `README.md` 裡描述 `schedules` 表欄位與排程建立方式的段落，反映新欄位集合與「排程觸發不落庫、失敗直接通知」的行為；驗證：人工檢視段落內容不再提及 `todo_id`/`trigger_type`/`action_payload`/`enabled`
- [x] 7.2 更新 `docs/architecture.html` 裡涉及 `schedules`/`runs` 表關係的圖示或說明文字，反映排程觸發不再經過 `runs` 表；驗證：人工檢視內容與新設計一致
