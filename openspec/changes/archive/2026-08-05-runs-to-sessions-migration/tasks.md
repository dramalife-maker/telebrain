## 1. sessions 表與 store 方法

- [x] 1.1 在 `db/schema.sql` 新增 `sessions` 表（`chat_id`、`thread_id`、`acp_session_id`、`agent`、`project_id`、`updated_at`，複合主鍵 `(chat_id, thread_id)`），移除 `runs` 表定義；對應設計決策「sessions 表取代 runs」與需求 "Sessions are persisted in a dedicated table, not the task-oriented runs table"。驗證：新增測試對 schema 做內省，斷言 `sessions` 表存在且 `runs` 表不存在。
- [x] 1.2 在 `db/store.py` 實作 `upsert_session(chat_id, thread_id, acp_session_id, agent, project_id)`、`get_session(chat_id, thread_id)`、`delete_session(chat_id, thread_id)`，並處理「同一 `chat_id` 的一般對話（`thread_id IS NULL`）只能有一筆」的應用層唯一性；對應需求 "A new session is persisted after opening"。驗證：新增測試涵蓋新增、查詢、覆寫、刪除，以及對同一 `chat_id` 重複寫入一般對話 session 時斷言只剩一筆最新紀錄。
- [x] 1.3 移除 `db/store.py`／`db/userdata.py` 中 `create_run`、`claim_next_pending`、`finish_run`、`reset_interrupted`、`active_run_in_thread`、`latest_run_in_thread`、`first_run_id_in_thread` 等圍繞 `runs` 表的方法；對應需求 "The runs table no longer exists"。驗證：`grep -rn "runs" src/telebrain` 除了 `sessions`／無關字串外沒有殘留的 `runs` 表方法呼叫；既有涵蓋這些方法的測試一併移除或改寫。

## 2. 被動 resume 流程

- [x] 2.1 實作一個共用的 session 取得函式（一般對話與任務 topic 共用）：先查記憶體登記表，沒有存活 session 則查 `sessions` 表，有紀錄則呼叫 `AgentBackend.resume_session()`；對應設計決策「一般對話與任務 topic 統一被動 resume」與需求 "Sessions resume passively, not eagerly on startup"、"A message triggers resume for its own thread only"。驗證：新增測試模擬 telebrain 重啟（新的記憶體登記表實例、保留同一份 `sessions` 表資料），斷言對某個 `(chat_id, thread_id)` 的下一則訊息觸發 `resume_session()`，且沒有其他 `(chat_id, thread_id)` 被連帶 resume。
- [x] 2.2 啟動流程（`__main__.py` `_start()`）移除任何在開機當下主動走訪 `sessions` 表並呼叫 `resume_session()` 的程式碼；對應需求 "Startup does not resume any session"。驗證：新增測試斷言 telebrain 啟動流程執行完畢後，`AgentBackend.resume_session()` 呼叫次數為 0。
- [x] 2.3 `resume_session()` 失敗（拋出例外或回傳失敗）時，改呼叫 `open_session()` 開新 session、更新 `sessions` 表為新的 `acp_session_id`，並照常處理觸發訊息、不額外送出提示訊息；對應設計決策「Resume 失敗時開新 session，不特別提示」與需求 "A failed resume falls back to opening a fresh session silently"、"No memory lost notice is sent"。驗證：新增測試模擬 `resume_session()` 拋出例外，斷言後續改呼叫 `open_session()`、`sessions` 表被更新、且送給使用者的回覆內容不包含任何「記憶遺失」相關文字。

## 3. _route_in_thread 重寫

- [x] 3.1 `__main__.py` 的 `_route_in_thread()` 移除 `store.create_run()` 呼叫，改為透過 2.1 的共用函式取得（必要時被動 resume）該 `(chat_id, thread_id)` 的既有 session，直接呼叫其 `prompt()`；對應設計決策「_route_in_thread() 改為餵訊息給既有 session」與需求 "Thread routing feeds messages to the existing session instead of creating new run records"。驗證：新增測試對已有 `sessions` 紀錄的 topic 送出第二則訊息，斷言沒有新的 `sessions` row 被建立（同一 `(chat_id, thread_id)` 只有一筆），且該訊息被送進既有 session 的 `prompt()`。
- [x] 3.2 忙碌判斷改用 session 物件自身的旗標（是否有 `prompt()` 呼叫進行中），不再讀 `runs` 表的 `status`；對應需求 "A busy session defers the new message"。驗證：新增測試在某 session 的 `prompt()` 尚未完成時送第二則訊息，斷言回覆「還在跑，等它回報完再說」且沒有觸發第二次 `prompt()` 呼叫。

## 4. 移除佇列序列化，topic 平行執行

- [x] 4.1 移除 `Executor.run_forever()` 的 `claim_next_pending()` 序列迴圈；新 topic 由 slash 指令觸發時，同步呼叫 `open_session()` 並開始處理，不經過任何佇列；對應設計決策「移除佇列序列化，topic 之間平行執行」與需求 "Topics execute in parallel, not through a serialized queue"。驗證：新增測試同時對兩個不同 `(chat_id, thread_id)` 發起 `prompt()`，斷言其中一個尚未完成時，另一個已經開始處理（不是等前一個完成才開始）。

## 5. 完成回報不留歷史

- [x] 5.1 `_compose_report()` 改為只依據當下呼叫 `session.prompt()` 拿到的 `Finished.stop_reason` 與 relay 內容（`thread-scoped-reply-channel` 引入的機制）組裝，不再讀寫任何持久化的執行狀態欄位；對應設計決策「不保留任務執行歷史紀錄」與需求 "No durable history of past task executions is retained"。驗證：新增測試斷言完成回報送出後，資料庫中沒有任何新增或更新的、記錄該次執行結果的 row（除了 1.2 的 `sessions` upsert 之外）。
- [x] 5.2 確認 `audit_log` 表的寫入路徑（越權嘗試、排程器錯誤）完全不受本次變更影響；對應需求 "audit_log is unaffected"。驗證：既有涵蓋 `audit_log` 寫入的測試（`test_permissions.py` 或等義測試）全數維持通過，不需修改。

## 6. 收尾與既有測試更新

- [x] 6.1 確認 `scheduler.py` 的排程執行邏輯不受本次變更影響（它本來就不使用 `runs` 表）。驗證：既有 `tests/test_scheduler.py` 全數維持通過，不需修改。
- [x] 6.2 執行完整測試套件，確認以上變更不破壞既有測試涵蓋範圍。驗證：`pytest` 全數通過。
