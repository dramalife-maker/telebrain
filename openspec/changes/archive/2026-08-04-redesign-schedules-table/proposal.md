## Why

現有 `schedules` 表（`todo_id, trigger_type, trigger_spec, timezone, action_type, action_payload, next_run_at, enabled`）跟 `runs` 表耦合，排程觸發後一律建立一筆 `runs` 記錄來追蹤執行狀態，即使排程觸發本來就不需要互動、不需要 session 接續。這造成兩個問題：欄位語意不直觀（`action_payload` 是 JSON blob，要跑 agent 或發通知的內容混在一起解析；once 排程用 `trigger_spec` 存 ISO 時間但看欄位名看不出來）；以及排程觸發留下的執行歷史使用者實際上看不到（存在資料庫裡，但使用者只在 Telegram 看通知），一旦排程執行失敗，錯誤可能只靜默留在 DB 裡沒人發現。

重新設計 `schedules` 表：拆平 JSON payload 成具名欄位、把排程的回報目的地（chat/topic）固定在排程本身而非依賴每次觸發建立的 run、拿掉排程觸發不需要的 session 接續與執行歷史機制，讓失敗直接透過 Telegram 通知使用者而不是靜默留在資料庫。

## What Changes

- **BREAKING**：`schedules` 表結構整表替換（drop & recreate，非漸進式 migration），欄位從 `todo_id/trigger_type/trigger_spec/timezone/action_type/action_payload/next_run_at/enabled` 改為 `title/kind/prompt/cron/is_recurring/next_run/status/chat_id/message_thread_id/sphere/project_id/agent_type/agent_model`
- **BREAKING**：排程觸發不再建立 `runs` 記錄——`runs.source = 'schedule'` 這條路徑整個移除，`runs` 表只服務 chat 觸發的任務；排程執行完全無狀態，不留執行歷史
- **BREAKING**：排程觸發的 agent 任務不接續 session（每次觸發都是全新對話），不留 `resume_session_id`
- 排程觸發失敗時直接發 Telegram 通知到該排程綁定的 `chat_id`/`message_thread_id`，不再只是留在資料庫的 `runs.status='failed'`
- 新增 `kind` 欄位取代 `action_type`：`static`（原 `notify`，`prompt` 內容原封不動發送）與 `agent`（`prompt` 當指令丟給 agent 執行後發送結果）
- 新增 `sphere` 欄位（enum `personal`/`work`），供使用者將排程分類為個人事務或工作事務
- 新增 `project_id`（nullable FK → `projects`），讓 `kind=agent` 的排程可以指定執行時的專案範圍（`kind=static` 時必須為 NULL，由應用層驗證）
- 新增 `agent_type`（對應 `config.py` 的 `agents` catalog key）與 `agent_model`（可覆蓋 catalog 的 model，NULL 則吃 catalog 預設）；`kind=agent` 時執行參數固定套用既有的 bypass permission args（排程觸發沒有人在線可以回答權限徵詢）
- 排程觸發目的地（`chat_id`/`message_thread_id`）固定在排程本身，取代原本「觸發時才由 run 決定要回覆到哪裡」的設計
- `status` 欄位取代 `enabled`：只有 `active`/`done` 兩態，無「暫停」狀態；`done` 僅能由使用者主動取消排程進入（cron 排程無自動失敗轉態；once 排程觸發完畢後自動轉為 `done`，取代現有靠 `next_run_at IS NULL` 猜測狀態的作法）
- `once` 排程改用 `is_recurring=false` 時借用 `cron` 欄位存本地時間 ISO 字串（沿用既有 `schedules.py::_parse_once` 對無 tzinfo 字串的解讀邏輯：視為排程宣告時區）
- 移除每筆排程可指定時區的彈性，改為全域統一固定 `Asia/Taipei`
- 移除 `todo_id` 欄位，`schedules` 與 `todos` 徹底脫鉤，不再支援「排程掛在某個待辦底下」

## Capabilities

### New Capabilities

- `schedule-management`：定義排程的建立、觸發判斷（cron/once 時間推算）、執行分派（static 直接發送 / agent 丟給 agent catalog 執行）、執行結果回報（含失敗通知），以及排程生命週期狀態（active/done）

### Modified Capabilities

(none)

## Impact

- Affected specs: `schedule-management`（新增）
- Affected code:
  - Modified:
    - src/telebrain/db/schema.sql
    - src/telebrain/schedules.py
    - src/telebrain/scheduler.py
    - src/telebrain/mcp/tools.py
    - src/telebrain/db/store.py
    - src/telebrain/db/userdata.py
    - src/telebrain/brain.py
    - src/telebrain/executor.py
    - tests/test_schedules.py
    - tests/test_scheduler.py
    - tests/test_mcp_tools.py
    - README.md
    - docs/architecture.html
  - New: (none)
  - Removed: (none)
