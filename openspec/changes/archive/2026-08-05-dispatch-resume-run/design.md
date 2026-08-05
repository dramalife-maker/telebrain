## Context

`dispatch` 是大腦唯一的派工入口，MCP 側走 `UserDataStore.create_run` 寫一列 `runs`，
telebrain 側 `Executor.run_forever` 以 `claim_next_pending()` 領取後執行。

`UserDataStore.create_run` 的參數是 `origin_chat_id / action_type / payload /
project_id / agent`，SQL 裡沒有 `message_thread_id` 欄位，所以 dispatch 建出來的 run
一律 `message_thread_id=NULL`；`Executor._execute` 取 topic 的邏輯是「有就沿用、沒有就
`open_thread`」，因此每次 dispatch 必然開新 topic。

對照組是使用者在任務 topic 裡直接講話：`_route_in_thread` 會用
`latest_run_in_thread()` 找到前一筆，建 run 時帶入 `message_thread_id` 與
`resume_session_id`（取 `acp_session_id` 或退回 `resume_session_id`），所以 topic 與
agent session 都接得回去。本次要做的事，就是把這條已存在的路徑再開一個 MCP 入口給大腦。

topic 名稱由 `_topic_title` 在 `open_thread` 當下算一次就固定，內容含第一筆 run 的編號；
而進度訊息（`_header`）與最終報告（`_compose_report`）用的是各自那一輪的 run 編號，
所以同一個 topic 裡會同時出現多個編號指同一件事。

## Goals / Non-Goals

**Goals:**

- 大腦能把同一件事的後續工作派回原本的 topic，不再另開一個。
- 接續時 worker 帶著前一輪的 agent session，不從零開始重讀。
- 使用者在一個 topic 裡看到的編號只有一個。
- 不帶 `resume_run` 時行為與現在逐字相同。

**Non-Goals:**

- 不新增讓大腦查詢執行歷史的工具。大腦 session 重開後不記得舊編號，此時就開新 topic。
- 不改 `runs` schema：不加欄位、不把接續改成覆蓋同一列、不清理無寫入路徑的殘留欄位
  （`schedule_id` / `pid` / `exit_code`）。
- 不改排程觸發的行為（排程不建 run，本次完全不碰 scheduler）。
- 不做以專案為單位的 topic 模型。

## Decisions

### `resume_run` 同時沿用 topic 與 agent session

只沿用 topic 而開全新 session 的話，worker 不記得前一輪，使用者會在同一個 topic 裡看到
它重問、重讀檔，這比分散在兩個 topic 更誤導。所以與 `_route_in_thread` 對齊，兩者一起。

### 以 topic 為解析單位，`resume_run` 只用來定位 topic

`resume_run` 的解析順序是：查出該 run 的 `message_thread_id` → 用該 topic 的最後一筆 run
取 agent session、專案、agent。因此大腦帶該 topic 裡任何一筆 run 的編號都得到相同結果。

替代方案是直接沿用 `resume_run` 那一筆的 session。否決原因：若大腦帶的是舊的（非最後一筆）
編號，會接回中間某條 session，等於在同一個 topic 裡分叉；而且它會與「對外顯示編號用第一筆」
互相打架——dispatch 回報 `#7`、真實 run 是 `#12`，大腦下次帶 `resume_run=7` 就會踩到。

### 專案不符時拒絕，agent 不符時沿用舊的

專案不符是實際的權限錯配：接回的 ACP session 的 cwd 是舊專案，而 `on_permission` 的
`writable` / `is_self` 用的是新專案。所以回錯誤字串、不建 run。

agent 不符不涉及權限，只是 session id 不跨 agent 通用，所以忽略本次的 `agent` 沿用舊的，
與 `_route_in_thread` 繼承 `previous.agent` 的做法一致。

### topic 還有未結束的 run 時拒絕接續

`Executor.run_forever` 是嚴格序列的（領一筆 → `await self._execute` → 才回頭領），所以
同 topic 兩筆 pending 不會並行寫檔，只會排隊。但排隊的第二筆會在第一筆結束後才拿到
session id，而它記下的 `resume_session_id` 是派工當下那一刻的值，等於接到一條更舊的
session。與其容許這種時序，不如比照 `_route_in_thread` 的「還在跑」處理，直接拒絕。

### `mode` 以本次呼叫為準，不沿用舊 run

`mode` 決定 `SessionMode.PLAN` 還是 `ASK`，是呼叫端當下明確表達的意圖，而且 `resume_session`
本來就吃 mode 參數。所以接續時照本次傳的值，不繼承舊 run 的 `action_type`。

### 對外顯示編號收斂到 topic 第一筆 run

新增一個「該 topic 最小 run 編號」的查詢，在 `Executor._execute` 於 `attach_thread` 之後
算出來（此時當前 run 已寫入 `message_thread_id`，新 topic 的情況下最小值就是它自己），
用於進度訊息標題與最終報告標題。日誌仍印真實的 `run.id`。

替代方案是加 `parent_run_id` 欄位。否決原因：同 topic 即同鏈這件事 `message_thread_id`
已經表達了，多一個欄位就多一處要維護的一致性。

### MCP 側自行實作所需的唯讀查詢

`UserDataStore` 與 `Store` 是兩個 writer 各自的入口（schema 註解的 D15），本來就有重複的
查詢。接續需要的幾個唯讀查詢加在 `UserDataStore` 上，不把 `Store` 拉進 MCP 行程。

## Implementation Contract

**行為（使用者可觀察）**

- 大腦在主對話追問同一件事時，工作出現在原本那個 topic 裡，不再開新 topic，且 worker
  記得前一輪做過什麼。
- 同一個 topic 內，topic 名稱、進度訊息標題、最終報告標題三者的編號一致。
- 不帶 `resume_run` 時開新 topic、開新 session，與現在相同。

**介面**

- `dispatch` 新增選填參數 `resume_run: int | None = None`，位置在既有參數之後，預設 `None`。
  docstring 需說明：只在延續某個既有任務時帶，值是先前 dispatch 回傳的 run 編號。
- `UserDataStore.create_run` 新增兩個 keyword 參數 `message_thread_id: str | None`、
  `resume_session_id: str | None`，預設皆為 `None`，並寫入 `runs` 對應欄位。
- `UserDataStore` 新增唯讀查詢：取單筆 run、取某 topic 最後一筆 run、取某 topic 未結束的
  run 編號（`status IN ('pending','running','waiting_input')`）、取某 topic 最小 run 編號。
- `Store` 新增取某 topic 最小 run 編號的查詢，供 executor 顯示用。
- `Executor` 的進度標題與報告標題改吃「顯示編號」而非 `run.id`。

**失敗模式（皆回字串給大腦、不建 run，比照既有 `_resolve_project` / `_check_agent` 風格）**

- `resume_run` 查不到 → 告知找不到該編號。
- 該 run 的 `message_thread_id` 為 NULL（從未開始執行）→ 告知它沒有對應 topic、不能接續。
- 該 topic 最後一筆 run 的 `project_id` 與本次 `project` 不同 → 告知它屬於哪個專案、
  不能用本次指定的專案接續。
- 該 topic 尚有未結束的 run → 告知還在跑，等它回報完再接續。
- 該 topic 最後一筆 run 沒有任何 session id（前一輪沒起成功）→ **不視為錯誤**，照樣接
  topic，`resume_session_id` 留 NULL，由 executor 開全新 session。

**驗收**

- `tests/test_mcp_tools.py` 新增涵蓋：接續成功時寫入的 `message_thread_id` 與
  `resume_session_id` 正確；帶舊編號與帶最後一筆編號結果相同；專案不符被拒；agent 不符
  時沿用舊 agent；查不到的編號被拒；無 topic 的 run 被拒；topic 有未結束 run 時被拒；
  不帶 `resume_run` 時 `message_thread_id` 與 `resume_session_id` 皆為 NULL。
- `tests/test_executor.py` 新增涵蓋：同一 topic 第二輪 run 的進度標題與最終報告標題用
  第一筆的編號；單輪（新 topic）時顯示編號等於自己的編號。
- `tests/test_brain.py` 斷言開場說明含 `resume_run` 的用法。
- `python -m pytest tests -q` 全綠。

**範圍內**

`src/telebrain/mcp/tools.py`、`src/telebrain/db/userdata.py`、`src/telebrain/db/store.py`、
`src/telebrain/executor.py`、`src/telebrain/brain.py` 的開場說明，以及上述測試與 README
的「怎麼用」一節。

**範圍外**

schema 變更、`runs` 殘留欄位清理、`scheduler.py`、`_route_in_thread` 的現有行為、
新增任何查詢執行歷史的 MCP 工具、`docs/architecture.html`。

## Risks / Trade-offs

- [大腦把不相關的工作接到舊 topic] → 影響限於 topic 歸類與 worker 帶著無關脈絡；權限不會
  跟著跑掉（專案不符會被擋）。docstring 明講只在同一件事的延續時使用。
- [接回的 session 已失效（agent CLI 重啟或 session 過期）] → `resume_session` 失敗，
  `run_forever` 外層 except 會標 failed 並回報到 topic。這與 `_route_in_thread` 現有的風險
  相同，不額外處理。
- [顯示編號與主鍵分離：使用者看到的 `#7` 在 `runs` 表可能對應多列] → 日誌與稽核仍用真實
  `run.id`；要追某一輪時以 topic + 時間定位。
- [`UserDataStore` 與 `Store` 的查詢重複] → 沿用既有的兩 writer 分責慣例，不引入共用層。
