## 1. 查詢層與寫入參數

- [x] 1.1 `UserDataStore.create_run` 能把 topic 與可接回的 session 寫進 `runs`：先在 `tests/test_mcp_tools.py` 的 `TestUserDataRuns` 新增 `test_帶入_topic_與_session_時如實寫入` 與 `test_不帶_topic_與_session_時兩欄為空`（此時應失敗），再加上兩個預設 None 的 keyword 參數讓它們轉綠。
- [x] 1.2 MCP 側自行實作所需的唯讀查詢：`UserDataStore` 提供取單筆 run、取某 topic 最後一筆 run（含專案名稱）、取某 topic 未結束 run 編號（`status IN ('pending','running','waiting_input')`）、取某 topic 最小 run 編號四個查詢；驗證 `test_topic_查詢在同一_topic_多筆_run_上的回傳值` 以「同一 topic 三筆 run 且其中一筆為 running」的資料斷言四者，並以 `test_topic_沒有_run_時查詢回_None` 斷言空 topic。
- [x] 1.3 executor 取得顯示用編號的來源：`Store` 提供取某 topic 最小 run 編號的查詢；驗證在 `tests/test_executor.py` 的 `TestStore` 新增 `test_topic_第一筆_run_編號`，斷言同 topic 多筆 run 時回最小編號、無 run 時回 None。

## 2. dispatch 接續路徑

- [x] 2.1 Dispatch continues an existing task topic：實作 `resume_run` 同時沿用 topic 與 agent session —— `dispatch` 新增選填 `resume_run`，接受時建出的 run 帶原 topic 的 `message_thread_id` 與可接回的 session id，省略時兩欄仍為 NULL；驗證新增 `test_接續時建出的_run_帶原_topic_與_session` 與 `test_不帶_resume_run_時不接_topic`。
- [x] 2.2 Continuation resolves through the topic, not the referenced run：實作「以 topic 為解析單位，`resume_run` 只用來定位 topic」—— 先由 `resume_run` 查出 `message_thread_id`，再由該 topic 最後一筆 run 取 session／專案／agent；驗證 `test_帶_topic_內任一編號都接到最後一筆的_session` 用 spec 例子（topic 內 run #7/#9/#12，session s1/s2/s3）斷言兩個編號得到同一個 `resume_session_id`，並以 `test_最後一筆沒有_session_時照樣接_topic` 斷言 session 欄位全空時仍接上 topic 而 `resume_session_id` 留 NULL。
- [x] 2.3 Continuation inherits the agent and honours the requested mode：實作「專案不符時拒絕，agent 不符時沿用舊的」當中的 agent 部分（衝突時忽略本次 `agent` 沿用 topic 現有的、不報錯），以及「`mode` 以本次呼叫為準，不沿用舊 run」；驗證 `test_agent_衝突時沿用_topic_現有的_agent` 與 `test_mode_以本次呼叫為準`，後者斷言舊 topic 為 `mode='do'` 而本次傳 `mode='investigate'` 時建出的 run 是 investigate。

## 3. 拒絕條件

- [x] 3.1 Dispatch rejects unusable continuation targets（前三種）：`resume_run` 查不到、referenced run 無 `message_thread_id`、以及「專案不符時拒絕，agent 不符時沿用舊的」的專案部分，三者皆回錯誤字串且不建立任何 run；驗證新增 `test_找不到的_resume_run_被擋下`、`test_沒有_topic_的_run_不能接續`、`test_專案不符被擋下`，各斷言回傳字串含辨識資訊（編號／專案名）且 `runs` 列數不變。
- [x] 3.2 實作「topic 還有未結束的 run 時拒絕接續」：referenced topic 內存在 `pending` / `running` / `waiting_input` 的 run 時回錯誤字串且不建立 run；驗證 `test_topic_還有未結束的_run_時被擋下` 對三種狀態各斷言一次。

## 4. 顯示編號

- [x] 4.1 One topic displays one run number：實作「對外顯示編號收斂到 topic 第一筆 run」—— `Executor._execute` 在 `attach_thread` 之後取該 topic 最小 run 編號，交接訊息、進度訊息標題、權限徵詢與最終報告都改用它，日誌仍印真實 `run.id`；驗證在 `tests/test_executor.py` 新增 `test_第二輪沿用_topic_第一筆的編號` 與 `test_新_topic_顯示自己的編號`。
- [x] 4.2 `dispatch` 的回傳字串與 topic 顯示編號一致：接續成功時回報的編號是該 topic 第一筆 run 的編號，未接續時回報新建 run 的編號；驗證 `test_接續後的回覆用_topic_第一筆的編號` 斷言接續後的回傳字串含 topic 第一筆編號。

## 5. 說明與文件

- [x] 5.1 大腦知道怎麼接續：`dispatch` 的 docstring 說明 `resume_run` 只在延續同一件事時帶、值取自先前 dispatch 回報的編號，且開場說明補一句同樣的用法；驗證 `tests/test_brain.py` 斷言開場說明含 `resume_run`，並人工複核 docstring 沒有出現「可以拿來歸類無關工作」這類誤導。
- [x] 5.2 README 的「怎麼用」一節說明在主對話追問同一件事會接回原 topic、大腦 session 重開後會另開新 topic；驗證內容審閱該節與本 change 的 Non-Goals 一致，並跑 `python -m pytest tests -q` 確認全綠。
