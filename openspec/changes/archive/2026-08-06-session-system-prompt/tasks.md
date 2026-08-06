## 1. Schema 遷移

- [x] 1.1 `db/schema.sql` 的 `projects`、`sessions` 兩張表各新增可空欄位 `system_prompt TEXT`；`db/store.py` 的 `Project`、`SessionRecord` dataclass 各新增 `system_prompt: str | None` 欄位，`get_project()`／`find_project()`／`get_session()` 的 SELECT 一併加上該欄位；對應 Requirement "A project can have a default system prompt" 與 "A thread can have its own system prompt, settable at any time"。驗證：新測試對既有（無 `system_prompt`）資料庫套用 schema 後，讀回的 `Project`／`SessionRecord` 該欄位為 `None`；對新寫入的列可正確讀回設定值。

## 2. `/project system` 子指令

- [x] 2.1 依設計決策「`/project system <名稱> <文字>` 沿用 `projects.py` 既有的 `set_writable()` 模式」，`projects.py` 新增 `set_system_prompt(con, name, text)`：非空 `text` 設定、空字串清除為 `NULL`、名稱查無時 raise `ProjectError`；`commands.py` 的 `_project()` 新增 `action == "system"` 分支（`rest[1:]` 全部 join 成文字），`USAGE` 加上這個子指令說明；對應 Requirement "A project can have a default system prompt"。驗證：新測試涵蓋「設定文字」「清除（空字串）」「查無專案名稱」三種情境，斷言 `projects.system_prompt` 欄位與指令回覆。

## 3. `sessions.system_prompt` 讀寫與 `/system` 指令

- [x] 3.1 依設計決策「`sessions.system_prompt` 用獨立的 `Store.set_session_system_prompt()` 更新,不經過 `upsert_session()`」，`Store` 新增 `set_session_system_prompt(chat_id, thread_id, text)`（只 `UPDATE` 該欄位，空字串／`None` 存 `NULL`），`upsert_session()` 新增可選參數 `system_prompt`（`_ensure_slot()` 呼叫時傳 `recorded.system_prompt if recorded else None`，維持既有值）；對應 Requirement "A thread can have its own system prompt, settable at any time"。驗證：新測試斷言 `set_session_system_prompt()` 寫入/清除後 `get_session()` 讀回正確，且不影響同一列的 `acp_session_id`／`agent`／`project_id`。
- [x] 3.2 `commands.py` 新增 `take_system(text) -> str | None`（辨識 `/system [文字]`，`None` 表示不是這個指令，空文字回傳空字串代表清除，非空文字回傳 trim 過的文字），`USAGE` 加上 `/system` 說明；`Brain` 新增 `set_system_prompt(chat_id, thread_id, text)`：呼叫 `_ensure_slot()` 確保 session 存在、`Store.set_session_system_prompt()` 寫入、非空文字時額外 `await slot.session.prompt(text)`（丟棄回應）並回傳確認文字；`__main__.py` 的 `_route()` 分派 `/system` 到這個新方法；對應 Requirement "A thread can have its own system prompt, settable at any time" 與 "Setting a thread's system prompt immediately sends it to the live session"。驗證：新的整合測試涵蓋「thread 已有 session」「thread 還沒有 session（一般對話語意開新的）」「同一 thread 二次 `/system` 覆蓋不累加」「空文字清除、不送 `prompt()`」四種情境，斷言 DB 寫入值、`session.prompt()` 呼叫次數與內容、以及使用者收到的確認回覆。

## 4. 建立新底層 session 時注入兩層 system prompt

- [x] 4.1 依設計決策「`_ensure_slot()` 在 `is_new` 為真時，依序送出專案預設與 thread 自己的 system prompt，放在既有 `_briefing()` 之前」，在 `brain.py` 抽出共用 helper（例如 `_send_system_prompts(session, project, recorded)`），依序送出 `project.system_prompt`（若有）、`recorded.system_prompt`（若有），各自一輪獨立、不轉發回應的 `prompt()`；在 `_ensure_slot()` 的 `is_new=True` 分支、既有 `_briefing()` 呼叫之前執行；`switch_agent()` 的無條件重建路徑也呼叫同一個 helper；對應 Requirement "A freshly created underlying session receives both system prompt layers"。驗證：新測試涵蓋「只有專案預設」「只有 thread 自己的」「兩者都有（順序：專案預設先、thread 自己的後）」「resume 成功（`is_new=False`）不重送任何一層」「`switch_agent()` 重建也送兩層」五種情境，斷言 `session.prompt()` 的呼叫序列與內容。

## 5. 修正 `/reset` 保留 project／agent／system prompt 綁定

- [x] 5.1 依設計決策「修正 `/reset`：`reload_session()` 在 `delete_session()` 之前先讀出舊紀錄,重開時原樣傳回」，`Brain.reload_session()` 改成 `_close_slot()` 之後不再呼叫 `store.delete_session()`，直接呼叫 `_ensure_slot(chat_id, thread_id)`（不帶 `project`／`agent_name`，讓 `_ensure_slot()` 內部從既有 `recorded` 自然讀出並用 upsert 覆蓋）；對應 Requirement "User can force-reload the brain session via slash command"（含新增的 "Reset preserves a project-scoped thread's binding"、"Reset preserves a thread's non-default agent binding" 兩個 scenario）。驗證：新測試涵蓋「`/task` 綁定專案的 thread 打 `/reset`」「綁定非預設 agent 的 thread 打 `/reset`」兩種情境，斷言重開後的 session 使用同一個 `project_id`／`agent`（cwd／backend 不退回預設值）；既有 `tests/test_brain.py` 對 `/reset` 基本行為（成功重載、無 session 時直接開新的、逐字重載確認訊息、取消進行中輪次）的測試維持通過。

## 6. 回歸驗證

- [x] 6.1 確認 `task-project-routing`（cwd 路由、writable 審查）與 `task-agent-flag`（agent 選擇、model/effort）既有行為不受本次變更影響。驗證：既有 `tests/test_brain.py`／`tests/test_main.py` 對應測試維持通過，不修改既有斷言內容。
- [x] 6.2 確認一般對話（`thread_id=None`）新開 session 時，`_briefing()` 仍然被送出，且送出順序在新增的 system prompt 兩層之後。驗證：既有測試維持通過，新測試斷言呼叫順序（system prompt 在前、`_briefing()` 在後）。
