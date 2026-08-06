## 1. 專案抽取：一次性 PLAN session 抽出 project 與濃縮標題

- [x] 1.1 依設計決策「用 Brain 自己的 backend 開一次性 PLAN session 做專案抽取」，新增抽取函式（`brain.py` 內部），輸入使用者 `/task` 原始描述與目前 `projects` 表（`enabled=1`）的 name/description/aliases 候選清單，用 `self._backend.open_session(mode=SessionMode.PLAN, ...)` 開一個不登記進 registry、用完即關的一次性 session，解析回覆的 JSON 取得 `(project, title)`；對應 Requirement "/task extracts a matching project and a condensed title from free text"。驗證：新測試涵蓋「描述提到已註冊專案名稱」「描述未提及任何專案」兩種情境，斷言回傳的 project 與 title。
- [x] 1.2 依設計決策「解析失敗、專案不存在、或呼叫本身出錯都走同一個回退路徑」，抽取函式對「JSON 解析失敗」「解析出的 project 名稱在 `Store.find_project()` 查無」「呼叫本身拋例外／逾時」三種情況統一回傳 `(None, <描述截斷前 128 字>)` 的回退值，且不對呼叫端拋出例外；對應 Requirement "Unmatched or failed extraction falls back to pre-existing /task behavior"。驗證：新測試分別模擬三種失敗情境，斷言回傳值與變更前 `/task` 的預設標題規則一致，且沒有例外往外傳播。
- [x] 1.3 `/task` 描述為空字串時，完全跳過抽取呼叫（不開一次性 session）；對應 Scenario "Empty /task description skips extraction"。驗證：新測試以空描述觸發流程，斷言抽取用的 `open_session` 未被呼叫。

## 2. cwd 路由與 project_id 持久化（`_ensure_slot`）

- [x] 2.1 依設計決策「`_ensure_slot` 新增可選的 `project` 參數，決定 cwd 並寫回 `project_id`」，`Brain._ensure_slot` 新增可選 `project: Project | None = None` 參數：非 `None` 時，傳給 `open_session`/`resume_session` 的 `cwd` 改用 `project.path`，傳給 `upsert_session` 的 `project_id` 改用 `project.id`（取代目前一律 `recorded.project_id if recorded else None` 的寫法）；對應 Requirement "A matched project determines the new session's working directory and is persisted"。驗證：新測試斷言傳入 `project` 後，backend 收到的 `cwd` 與 store 收到的 `project_id` 皆符合該 project。
- [x] 2.2 `_ensure_slot` 的 resume 分支新增：當 `recorded.project_id` 非 `None` 但呼叫端這次沒有主動傳入 `project` 時，改用 `store.get_project(recorded.project_id)` 查回 `Project` 並用其 `path` 當 `resume_session()` 的 `cwd`；查無（專案已被移除或停用）時回退成 `self._workdir`，且不擋、不錯誤回覆該筆觸發訊息；對應 Requirement "Resuming a project-scoped thread session re-derives cwd from the persisted project_id"。驗證：新測試分別涵蓋「project 仍存在」與「project 已被移除/停用」兩種情境，斷言 `resume_session()` 收到的 `cwd` 及訊息仍被正常處理（未被擋下）。
- [x] 2.3 `Brain.open_thread_session` 簽名加上 `project: Project | None = None` 並原樣轉呼叫 `_ensure_slot`；對應 Requirement "A matched project determines the new session's working directory and is persisted"。驗證：新測試斷言呼叫 `open_thread_session(chat_id, thread_id, project=p)` 時，`p` 會被轉呼叫進 `_ensure_slot`。

## 3. Writable 審查：`_gate_for(project)` closure

- [x] 3.1 依設計決策「用 `_gate_for(project)` closure 取代單一 `_gate` bound method，只在專案已知的 thread 上接 `decide()`」，新增 `Brain._gate_for(project: Project | None) -> PermissionHandler`：`project is None` 時行為完全等同現有 `_gate`；`project is not None` 時，非 MCP 白名單動作改用 `permissions.decide(Context(action=..., trigger=Trigger.CHAT, writable=project.writable, is_self=False, in_scope=True, bypass=self._bypass_source()))`，`Decision.ALLOW` 放行，其餘（`ASK`/`DENY`）一律拒絕並寫入 `add_audit_log`；對應 Requirement "Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag"。驗證：新測試涵蓋 `writable=0/1` × 全域 bypass 開/關 四種組合下非白名單動作的放行結果，並涵蓋 Scenario "MCP-whitelisted actions bypass project gating"（白名單動作不受 `writable` 影響）。
- [x] 3.2 `_ensure_slot` 依 `project` 是否為 `None`，選擇把 `self._gate` 或 `self._gate_for(project)` 傳給 `open_session`/`resume_session` 的 `on_permission` 參數；對應同一 Requirement。驗證：新測試斷言 project 已知的 session 在收到非白名單、`writable=0` 的請求時被拒絕，project 未知的 session（一般對話）行為與變更前一致。

## 4. 開 topic 後自動執行原句

- [x] 4.1 新增 `Brain.run_in_thread(chat_id, thread_id, text)`：對已登記的 thread slot 送出「…」佔位訊息、呼叫 `slot.session.prompt(text)`、收集 `stream_buf`、比照 `handle()` 的逾時／例外處理，最後把佔位訊息 `edit()` 成正式回覆；對應 Requirement "/task auto-executes the original description in the newly opened session"。驗證：新測試比照既有 `tests/test_brain.py` 對 `handle()` 的測試風格，斷言佔位訊息先被送出、最終被 `edit()` 成執行結果。
- [x] 4.2 依設計決策「`/task` 開新 topic 後立刻執行原句，執行流程比照 `handle()`」，`__main__.py` 的 `_open_task_topic()` 改為：先呼叫抽取函式取得 `(project, title)` → 用 `title` 開 topic → `Brain.open_thread_session(chat_id, thread_id, project=project)` → `Brain.run_in_thread(chat_id, thread_id, text=<原始描述>)`；原群組收到的 `/task` 回覆維持簡短確認（新 topic 已開），不等待執行完成才回覆；對應 Requirement "/task auto-executes the original description in the newly opened session" 與 Scenario "Task description executes automatically after topic creation"。驗證：新的整合測試（比照 `tests/test_main.py` 風格）涵蓋「比對到專案」與「比對不到專案」兩條路徑，斷言原群組只收到簡短確認、新 topic 收到執行結果的 edit。

## 5. 回歸驗證

- [x] 5.1 確認 `commands.py` 的 `take_task()` 解析行為（含空描述、`usage` 錯誤參數判定）完全不變。驗證：既有 `tests/test_commands.py` 全數維持通過，不修改既有斷言內容。
- [x] 5.2 確認一般對話（`thread_id=None`）與非 `/task` 開出、無對應專案的 thread，其 `_gate` 判斷與 cwd 決定邏輯與變更前一致；對應 Requirement "Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag" 中「無已知專案時，權限判斷維持變更前行為」的部分。驗證：既有 `tests/test_brain.py` 測試全數維持通過，不修改既有斷言內容。
