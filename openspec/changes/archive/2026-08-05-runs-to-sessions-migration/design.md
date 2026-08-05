## Context

`thread-scoped-reply-channel`（已 park，尚未套用）引入了 session-per-thread 的概念：每個 `(chat_id, thread_id)` 對應一條持續存在的 ACP session，agent 端 `dispatch` 工具被移除。但那個 change 只處理了 agent 端 `dispatch` 的移除，沒有處理現行核心路由邏輯 `_route_in_thread()`（`src/telebrain/__main__.py:278-310`）——它在使用者於任務 topic 裡多傳一則訊息時，仍會呼叫 `store.create_run()` 建立一筆新的 `runs` row，用 `resume_session_id` 接回同一條 ACP session。這是「一則訊息一筆 row」的離散任務模型，跟 session-per-thread 的「一個 session 持續存在」互相矛盾。

`runs` 表（`db/schema.sql:75-107`）目前的用途：
1. Executor 的佇列（`claim_next_pending()`／`create_run()`／`finish_run()`），原本由 agent 端 `dispatch` 工具填入，`thread-scoped-reply-channel` 套用後這個入口已經拿掉。
2. `_route_in_thread()` 直接呼叫 `store.create_run()`，跟 `dispatch` 工具無關，是獨立的入口，本 change 要處理。
3. `status`（pending/running/ok/failed/cancelled/interrupted/waiting_input）、`action_type`、`payload`、`output`、`error` 等欄位，支撐 `_compose_report()` 的完成回報與任務歷史查詢。

`scheduler.py` 完全不使用 `runs` 表（`_run_agent()` 自己開一條獨立 session、跑完即丟、直接回報），不受本 change 影響。

一般對話 session（原 Brain，現為 `thread_id=None` 的 session）目前完全不持久化 `acp_session_id`（`brain.py:171-196` `_ensure_session()`），telebrain 重啟即失憶，這是既有已知、先前刻意延後的限制。

## Goals / Non-Goals

**Goals:**

- 用語意乾淨的 `sessions` 表取代 `runs`，讓「一個 `(chat_id, thread_id)` 一條持續存在的 session」這個概念在資料層與程式碼層一致，不再有離散任務的殘留語意。
- 一般對話與任務 topic 統一支援「被動 resume」：telebrain 重啟後不主動拉回任何 session，等使用者實際傳訊息時才嘗試 resume。
- `_route_in_thread()` 不再對 topic 裡的每則後續訊息建立新的 `runs`／執行紀錄，改為直接把訊息餵給既有 session。
- 移除佇列序列化，讓不同 topic 之間可以平行執行。

**Non-Goals:**

- 不設計 slash 指令開新 topic 的完整語法、權限模型——這是 `thread-scoped-reply-channel` 的 Non-Goal，本 change 繼續維持不處理。
- 不對平行執行的任務數量做限流或上限管理；本 change 只是移除既有的序列化限制，不引入新的資源管控機制。
- 不改動 `audit_log` 表或其權限稽核用途；任務執行歷史紀錄的移除只涉及 `runs` 表，跟 `audit_log` 是兩回事。
- 不重複處理 `thread-scoped-reply-channel` 已經定案的內容（agent 端 `dispatch` 工具移除、`send_message`／格式選擇機制、`ChatAdapter.format` 參數），也不對派工接續與大腦重載這兩塊既有 spec 再產生 delta——避免跟前一個 change 的 delta 衝突。
- 不設計「使用者可以主動要求 resume」之類的介面；resume 只在被動情境（收到訊息時）觸發。

## Decisions

### sessions 表取代 runs

新增 `sessions` 表：

```sql
CREATE TABLE sessions (
    chat_id        TEXT    NOT NULL,
    thread_id      TEXT,
    acp_session_id TEXT    NOT NULL,
    agent          TEXT    NOT NULL,
    project_id     INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    updated_at     TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (chat_id, thread_id)
);
```

`thread_id` 為 `NULL` 代表一般對話；SQLite 的 `PRIMARY KEY` 在 `NULL` 欄位上不強制唯一（多個 `NULL` 視為不同值），因此一般對話的唯一性改由應用層保證（每個 `chat_id` 至多一筆 `thread_id IS NULL` 的 row，由寫入邏輯檢查而非資料庫約束）。

`runs` 表整個移除，含 `status`、`action_type`、`payload`、`output`、`error`、`schedule_id`、`interactive`、`pid`、`exit_code`、`total_tokens`、`started_at`、`finished_at` 等欄位；`resume_session_id` 這個概念被 `sessions.acp_session_id` 取代（不再需要區分「當初開的 session」與「後來要接回的 session」，因為現在只有一條持續存在的 session）。

理由：`runs` 現有欄位全部是「離散任務、有終止狀態」的假設，跟「持續存在的 session」語意不合；與其在同一張表上疊加兩種語意（曾在 grill-me 討論中評估過，見 Alternatives），不如乾淨切開。

考慮過的替代方案：
1. 在 `runs` 表加狀態值（如 `idle`）代表「這是常駐 session，非任務」，`action_type`/`payload` 填佔位值。捨棄理由：任何掃 `runs` 的既有程式碼（任務清單、可能的報表）都要記得排除這類特殊 row，長期是隱性負擔。
2. 放寬 `runs` 現有欄位的 NOT NULL／CHECK 限制，讓兩種形狀共用一張表、用 NULL 分辨。捨棄理由：表的完整性保證變弱，查詢者要先搞懂「這欄位在這個情境下可能是 NULL」。

### 一般對話與任務 topic 統一被動 resume

`sessions` 表持久化 `acp_session_id`，但 telebrain 啟動時不主動讀取並 resume 任何一條。改為：收到一則訊息（一般對話或 topic 內）時，先查 session 登記表（`thread-scoped-reply-channel` 引入的記憶體登記表，見該 change 的 design.md）；若登記表內沒有存活的 session，再查 `sessions` 表是否有該 `(chat_id, thread_id)` 的既有 `acp_session_id`，有則呼叫 `AgentBackend.resume_session()`，沒有則呼叫 `open_session()` 開全新的。

理由：使用者要求「不用主動/急切 resume」——開機時把所有曾經活過的一般對話都拉回來，會在啟動當下製造一次性的資源尖峰（多個 ACP agent 行程同時啟動），而且很多對話可能之後根本不會再有人講話。被動 resume 把這個成本攤到「真的有人要用」的當下。

### Resume 失敗時開新 session，不特別提示

`resume_session()` 失敗（底層 ACP session 已不存在，例如 agent CLI 行程已被系統回收、或 session 已過期）時，系統 SHALL 呼叫 `open_session()` 開一條全新 session、送出對應的 briefing（一般對話沿用現行 `_ensure_session()` 的 briefing 邏輯；topic 則不送 briefing，直接處理這則訊息），並照常處理使用者這則訊息，不額外插入一則「你的對話記憶遺失了」之類的系統訊息。

理由：這是既有已知限制（`architecture.html:854` 記錄的「重開等於失憶」）的延續，只是觸發時機從「telebrain 重啟當下」延後到「使用者下一次講話」；額外提示不會改變使用者能拿到的體驗，只是多一則雜訊。

### _route_in_thread() 改為餵訊息給既有 session

`__main__.py` 的 `_route_in_thread()` 不再呼叫 `store.create_run()` 建立新 row。改為：查（必要時被動 resume）該 `(chat_id, thread_id)` 對應的既有 session，直接呼叫其 `prompt()`。原本「topic 還有 run 在跑，等它回報完再說」的忙碌判斷（現行 `active_run_in_thread()` 檢查）改為由該 session 物件自身的忙碌狀態判斷（例如是否有一個 `prompt()` 呼叫尚未完成），不再依賴 `runs` 表的 `status` 欄位。

### 移除佇列序列化，topic 之間平行執行

`Executor.run_forever()` 原本的 `while True: run = claim_next_pending(); await self._execute(run)` 序列迴圈整個移除。新 topic 由 slash 指令觸發時，直接同步呼叫 `open_session()` 並開始處理，不經過任何佇列。不同 `(chat_id, thread_id)` 的 session 各自獨立執行，互不等待。

理由：佇列序列化是舊模型「一次只跑一個 run」的副作用，不是刻意設計的資源限制；使用者確認不需要保留這個限制。

### 不保留任務執行歷史紀錄

不再有任何可查詢「過去執行過哪些任務、成功失敗各幾次」的 DB 紀錄。完成回報（沿用 `_compose_report()` 的組裝邏輯，資料來源改為當下的 `result.stop_reason` 與 relay 內容，不再讀寫 `runs.status`/`output`）送出後即成為 Telegram topic 訊息歷史的一部分，不再另外持久化。`audit_log` 表（記錄越權嘗試與排程器錯誤，跟任務執行歷史是不同用途）維持不動。

## Implementation Contract

**`sessions` 表**
- Schema 如上；讀寫封裝在 `src/telebrain/db/store.py`，新增方法取代原本圍繞 `runs` 的方法：
  - `upsert_session(chat_id, thread_id, acp_session_id, agent, project_id)`：新開或 resume 成功後呼叫，寫入/更新一筆。
  - `get_session(chat_id, thread_id) -> SessionRecord | None`：查詢既有的 `acp_session_id`／`agent`／`project_id`。
  - `delete_session(chat_id, thread_id)`：session 被關閉（例如 `/reset`）時呼叫，清掉持久化紀錄。
- 移除 `create_run`、`claim_next_pending`、`finish_run`、`reset_interrupted`、`active_run_in_thread`、`latest_run_in_thread`、`first_run_id_in_thread` 等圍繞 `runs` 表的方法（`db/store.py`、`db/userdata.py`）。

**被動 resume 流程**（一般對話與任務 topic 共用）
- 收到訊息／slash 指令觸發新 topic 時：
  1. 查記憶體登記表（`thread-scoped-reply-channel` 引入）：有存活 session → 直接用。
  2. 沒有 → 查 `sessions` 表：有紀錄 → 呼叫 `resume_session_id`＝該紀錄的 `acp_session_id`、`agent`＝該紀錄的 `agent`，若成功則把回傳的 session 物件放入記憶體登記表並繼續；若 `resume_session()` 拋出例外或回傳失敗，視為 resume 失敗。
  3. 沒有紀錄，或 resume 失敗 → 呼叫 `open_session()` 開新的，成功後呼叫 `upsert_session()` 寫入 `sessions` 表，並放入記憶體登記表。
- 每次成功 `open_session()`／`resume_session()` 後，都呼叫 `upsert_session()` 確保 `sessions` 表的 `acp_session_id` 是最新的（ACP session id 在 resume 後可能改變，需要覆寫舊值，`agents/acp.py:192` 的 `大腦開了新 session` 日誌顯示新 session id 與舊的不同）。

**`_route_in_thread()` 行為**
- 輸入：一則屬於某個 `message_thread_id` 的訊息。
- 行為：查對應 session（依上方流程），若該 session 目前有其他 `prompt()` 呼叫尚未完成，回覆使用者「還在跑，等它回報完再說」（沿用現行文案與行為，只是判斷依據從 `runs` 表狀態改為 session 物件的忙碌旗標）；否則呼叫該 session 的 `prompt()` 處理這則訊息。
- 失敗模式：該 `(chat_id, thread_id)` 從未有過 session（例如 topic 不是由本系統的 slash 指令開的）時，維持現行「找不到就不處理」的行為（`_route_in_thread()` 回傳 `False`，讓上層邏輯決定後續）。

**平行執行**
- `Executor` 不再有 `run_forever()` 佇列迴圈；新 topic 的 session 開啟與後續訊息處理都是各自獨立的 async 呼叫，不共用互斥鎖。多個 topic 的 `prompt()` 可以同時進行中。

**完成回報**
- 沿用 `_compose_report()` 的組裝邏輯（run 識別字改用 `(chat_id, thread_id)` 或 topic 標題，不再有遞增的 `run_id`），資料來源改為當下呼叫 `session.prompt()` 拿到的 `Finished.stop_reason` 與（依 `thread-scoped-reply-channel` 引入的 relay 機制取得的）`send_message` 內容，不寫入任何持久化的執行狀態。

**驗收方式**
- 新增測試涵蓋：`sessions` 表的 `upsert_session`/`get_session`/`delete_session` 三個方法的基本讀寫。
- 新增測試模擬「telebrain 重啟」（以新的記憶體登記表實例、但保留同一份 `sessions` 表資料）情境下，`_route_in_thread()` 對既有 topic 的下一則訊息觸發 `resume_session()` 而非 `open_session()`。
- 新增測試模擬 `resume_session()` 拋出例外，斷言後續改呼叫 `open_session()` 且不中斷訊息處理。
- 新增測試斷言兩個不同 `(chat_id, thread_id)` 的 `prompt()` 呼叫可以同時進行中（不互相阻塞）。
- 確認 `schema.sql` 不再定義 `runs` 表；`grep -r "runs" src/telebrain` 除了 `sessions`／無關字串外沒有殘留的 `runs` 表引用。

## Risks / Trade-offs

- **[Risk]** 拿掉佇列序列化後，多個 topic 同時執行可能同時起多個 agent CLI 子行程，資源使用不可預期 → **Mitigation**：本次不引入限流機制（已列入 Non-Goals），使用者已確認接受這個取捨；未來真的需要時可另開 change 處理。
- **[Risk]** `sessions` 表用 `(chat_id, thread_id)` 複合主鍵，`thread_id` 為 `NULL` 時 SQLite 不強制唯一，需要應用層自行保證一般對話每個 `chat_id` 只有一筆 → **Mitigation**：`upsert_session()` 內部先查後寫（或用交易包裹的 `INSERT ... ON CONFLICT` 搭配應用層對 `NULL` 的特殊處理），並在測試中涵蓋「同一 `chat_id` 重複寫入一般對話 session」的情況。
- **[Risk]** 移除任務執行歷史紀錄是 BREAKING 變更，任何依賴查詢過去 `runs` 資料的既有功能（若存在）會失效 → **Mitigation**：已確認除了完成回報本身，沒有其他既有功能依賴 `runs` 的歷史查詢；`audit_log` 是獨立機制，不受影響。
- **[Risk]** Resume 失敗時開新 session 沒有提示使用者，可能讓使用者誤以為 agent「忘記」了先前講過的話而困惑 → **Mitigation**：這是延續既有已知限制的既定取捨（見 Goals），非本次新增的體驗劣化。

## Migration Plan

1. 新增 `sessions` 表（`db/schema.sql`），實作 `upsert_session`/`get_session`/`delete_session`（`db/store.py`）。
2. 實作被動 resume 流程，套用到一般對話與 `_route_in_thread()` 兩處。
3. 重寫 `_route_in_thread()`：拿掉 `store.create_run()` 呼叫，改為餵訊息給既有 session；忙碌判斷改用 session 物件的旗標。
4. 移除 `Executor.run_forever()` 的佇列序列化；新 topic 由 slash 指令同步開 session。
5. 移除 `runs` 表定義與所有圍繞它的 store 方法；移除 `_compose_report()` 對 `runs.status`/`output` 的讀寫依賴，改為當下組裝。
6. 確認 `scheduler.py` 不受影響（本來就不用 `runs`）。

沒有既有 `runs` 資料需要遷移到 `sessions`——`runs` 表裡的歷史紀錄本次直接捨棄（Goals 已明確不保留任務執行歷史）。若切換後發現問題，回退需要同時復原 `db/schema.sql`（重建 `runs` 表定義）與相關程式碼，屬於一次性的 schema 變更，沒有漸進式的雙軌並存設計。
