## Why

大腦在結構上不可能把工作派回既有 topic。`UserDataStore.create_run` 的參數只有
`origin_chat_id / action_type / payload / project_id / agent`，沒有 `message_thread_id`，
所以每一次 `dispatch` 建出來的 run 必然 `message_thread_id=NULL`，`Executor._execute`
必然走 `open_thread` 開新 topic。

結果是使用者在主對話裡追問同一件事時，同一件工作被拆散在多個 topic 裡瀏覽。
（在任務 topic 裡追問不受影響，`_route_in_thread` 已經會沿用原 topic 並接回 session。）

同一個 topic 裡的編號也對不上：topic 名稱由 `_topic_title` 在開 topic 當下算一次，
永遠是第一筆 run 的編號，而後續每一輪的進度訊息與最終報告用的是各自的 run 編號。

## What Changes

- `dispatch` 新增選填參數 `resume_run: int`。帶了就把這次工作接到那筆 run 所在的
  topic，沿用該 topic 的 `message_thread_id`，並接回該 topic 最後一筆 run 的
  agent session；不帶則行為與現在完全相同（開新 topic、開新 session）。
- `resume_run` 的解析方式是「先查出它的 `message_thread_id`，再取該 topic 最後一筆
  run」取得 session／專案／agent，所以大腦帶該 topic 裡任何一筆 run 的編號都得到
  相同結果。
- `resume_run` 指向的 run 屬於別的專案時，`dispatch` 回錯誤字串讓大腦自行修正，
  不建立 run。理由是接回的 ACP session 的 cwd 是舊專案，而權限判斷會用新專案，
  兩者錯配。
- `resume_run` 帶了 `agent` 且與舊 run 不同時，忽略 `agent` 沿用舊的（session id
  不跨 agent 通用），不視為錯誤。
- `resume_run` 指向的 topic 還有未結束的 run 時，`dispatch` 回錯誤字串，不建立 run。
- 對外顯示的編號收斂到該 topic 第一筆 run 的編號：進度訊息標題、最終報告標題、
  以及 `dispatch` 的回傳字串都用它，與 topic 名稱一致。
- 大腦開場說明補一句 `resume_run` 的用法。

## Non-Goals

- 不新增讓大腦查詢執行歷史的工具。大腦 session 重開（`session_reset_after_hours`
  或 `/reset`）後不記得先前的 run 編號，此時就當作新任務開新 topic，接受這個結果。
- 不改 `runs` 的 schema。接續仍然每輪一列，不加 `parent_run_id`，也不把接續改成
  覆蓋同一列——`runs` 同時是佇列（`claim_next_pending` 只認 `status=pending`）與
  執行紀錄，讓終態 run 回到 `pending` 會讓 `reset_interrupted` 與 `finish_run`
  的語意變得模稜兩可，換到的只是少幾列資料。
- 不清理 `runs.schedule_id` / `pid` / `exit_code` 這些無寫入路徑的殘留欄位。
- 不改「一個專案固定一個 topic」這種以專案為單位的 topic 模型。

## Capabilities

### New Capabilities

- `dispatch-run-continuation`: 大腦透過 `dispatch` 把後續工作接到既有任務 topic
  的行為，含 topic 與 agent session 的沿用規則、拒絕條件，以及對外顯示編號的收斂。

### Modified Capabilities

(none)

## Impact

- Affected specs: `dispatch-run-continuation`
- Affected code:
  - Modified:
    - src/telebrain/mcp/tools.py
    - src/telebrain/db/userdata.py
    - src/telebrain/executor.py
    - src/telebrain/brain.py
    - tests/test_mcp_tools.py
    - tests/test_executor.py
    - tests/test_brain.py
    - README.md
  - New: (none)
  - Removed: (none)
