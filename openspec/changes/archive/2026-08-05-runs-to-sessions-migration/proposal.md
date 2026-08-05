## Why

`runs` 表目前不只被 agent 端的 `dispatch` 工具使用，還被現行核心路由邏輯 `_route_in_thread()`（`src/telebrain/__main__.py`）使用：使用者在一個任務 topic 裡多傳一則訊息，就會建立一筆新的 `runs` row、用 `resume_session_id` 接回同一條 ACP session。這正是「一則訊息一筆 row」的離散任務模型，跟 `thread-scoped-reply-channel`（已 park，尚未套用）引入的 session-per-thread 概念（一個 `(chat_id, thread_id)` 對應一條持續存在的 session）互相矛盾。`thread-scoped-reply-channel` 只處理了 agent 端 `dispatch` 工具的移除，沒有處理 `_route_in_thread()` 這個更底層的路由機制，也沒有處理「一般對話 session 重啟後失憶」這個既有已知限制。這個 change 補齊這兩塊：把 `runs` 整個換成語意乾淨的 `sessions` 表，並讓一般對話與任務 topic 統一支援「被動 resume」。

**此 change 依賴 `thread-scoped-reply-channel` 先套用**：後者引入 session-per-thread 概念、拔掉 agent 端 `dispatch` 工具、加入 `send_message`/格式選擇機制。這個 change 建立在那之上，處理 `thread-scoped-reply-channel` 明確排除在範圍外的「session 持久化與 resume」，並修正它未涵蓋到的 `_route_in_thread()` 路由邏輯。實作順序：先套用 `thread-scoped-reply-channel`，再套用這個 change。

## What Changes

- **BREAKING**：`runs` 表整個移除，含其任務導向欄位（`status`、`action_type`、`payload`、`output`、`error`、`schedule_id` 等）。改為新增 `sessions` 表：`chat_id`、`thread_id`（可為 `NULL`，`NULL` 代表一般對話）、`acp_session_id`、`agent`、`project_id`、`updated_at`。
- 一般對話與任務 topic 統一支援**被動 resume**：telebrain 重啟後不主動把任何 session 拉回來；等使用者實際傳訊息到某個 `(chat_id, thread_id)` 時，才用 `sessions` 表存的 `acp_session_id` 呼叫 `AgentBackend.resume_session()`。
- Resume 失敗（底層 ACP session 已不存在）時，直接開一條全新 session（等同現行 `_ensure_session()` 開新 session 的邏輯），送一次 briefing，不特別提示使用者「記憶不見了」——延續既有已知限制，只是把觸發時機從「telebrain 重啟當下」延後到「使用者下一次講話」。
- **BREAKING**：`_route_in_thread()`（`src/telebrain/__main__.py`）重寫：不再對 topic 裡的每則後續訊息建立新的 `runs` row，改成查 `sessions` 表／記憶體登記表找到（必要時 resume）對應的既有 session，直接把訊息餵給它。
- **BREAKING**：拿掉 `Executor.run_forever()` 原本靠 `claim_next_pending()` 做的佇列序列化（現行一次只執行一個 run）。新 topic 由 slash 指令觸發時同步直接開 session；不同 topic 之間可以平行執行，不再互相排隊等待。
- 不再保留任務執行歷史紀錄（不再有 `runs.status`/`output` 這種可查詢的過去任務清單）。Telegram 的 topic 訊息本身就是持續存在、可回頭查看的紀錄。既有的 `audit_log` 表（權限稽核用途）不受影響、維持不動。

## Capabilities

### New Capabilities

- `session-persistence`: 以 `sessions` 表持久化每個 `(chat_id, thread_id)` 的 `acp_session_id`；telebrain 重啟後不主動拉回 session，等使用者傳訊息時才被動 resume；resume 失敗時開新 session 取代；`_route_in_thread()` 改為餵訊息給既有 session 而非建立新 run；topic 之間平行執行，不再排隊序列化；不保留任務執行歷史紀錄。

### Modified Capabilities

(none — 派工接續與大腦重載這兩塊行為的變更已經在前一個 change 處理過，本次不重複產生 delta)

## Impact

- Affected specs: `session-persistence`（新增）
- Affected code:
  - Modified: `src/telebrain/__main__.py`（`_route_in_thread()` 重寫、slash 指令同步開 session）, `src/telebrain/executor.py`（拿掉 `claim_next_pending()` 佇列序列化）, `src/telebrain/db/store.py`, `src/telebrain/db/userdata.py`, `src/telebrain/db/schema.sql`（移除 `runs` 表、新增 `sessions` 表）, `src/telebrain/agents/base.py`（如需調整 `resume_session()` 呼叫慣例）
  - New: 無新增檔案；`sessions` 表的存取邏輯併入既有 `src/telebrain/db/store.py`
  - Removed: `src/telebrain/db/schema.sql` 中的 `runs` 表定義；`store.py`／`userdata.py` 中 `create_run`、`claim_next_pending`、`reset_interrupted`、`finish_run` 等圍繞 `runs` 表的方法
