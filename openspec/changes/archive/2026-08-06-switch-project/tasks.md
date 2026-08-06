## 1. `commands.py`：`/project switch` 解析與驗證

- [x] 1.1 新增 `take_project_switch(text: str, project_names: Collection[str]) -> str | Literal["usage"] | None`：辨識 `/project switch <名稱>`；`<名稱>` 為 `none`（大小寫不拘）一律視為合法的清除值，不需要出現在 `project_names` 裡；否則 `<名稱>` 必須在 `project_names` 內，不合法或缺值回傳 `"usage"`；`USAGE` 說明文字加上 `/project switch <名稱>|none`；對應 Requirement "/project switch rebinds the current chat or topic session to a named enabled project"、"/project switch none clears the project binding"、"Invalid or missing /project switch name is rejected without mutating the session"。驗證：新測試涵蓋「合法專案名稱」「`none`／`NONE`／`None` 等大小寫」「查無的名稱」「缺 `<名稱>`」四種輸入，斷言回傳值。

## 2. `Brain.switch_project()`：重建 session 並保留 agent 綁定

- [x] 2.1 新增 `Brain.switch_project(chat_id, thread_id, name)`：`name` 不是 `none` 時用 `self._store.find_project(name)` 解析（查無時回傳錯誤字串，不重建現有 session，防禦性重驗、不假設 commands.py 一定驗證過）；解析成功（或 `name` 為 `none`）後比照既有 `switch_agent()` 的重建流程——取消進行中輪次、`_close_slot()`、依新專案（或 `None`）決定 `cwd` 與 `_gate_for`／`_gate`、用 `self._resolve_agent(None, recorded.agent if recorded is not None else None)` 保留這個 thread 原本的 agent（不覆寫）、開新 session、`upsert_session()` 寫入新的 `project_id`（`none` 時為 `None`）並保留原本的 `agent`／`system_prompt`、呼叫既有 `_send_system_prompts(session, project, recorded)`；對應 Requirement "/project switch rebinds the current chat or topic session to a named enabled project"、"/project switch none clears the project binding"、"Switching project preserves the agent binding"、"A rebuilt session receives both system prompt layers"。驗證：新測試涵蓋「切到另一個已註冊專案」「切到 `none` 清除綁定」「保留原本非預設 agent 不被覆寫」「重建後依序收到新專案的 `system_prompt`（若有）與這個 thread 自己的 `sessions.system_prompt`（若有）」四種情境，斷言 `open_session()`／`resume` 未被呼叫（一律重建）、收到的 `cwd`／backend／model／effort、`upsert_session()` 寫入值、`session.prompt()` 呼叫序列與內容。

## 3. `__main__.py` 整合

- [x] 3.1 `_route()` 新增分派：`commands.take_project_switch(msg.text, <目前 enabled 專案名稱集合>)` 回傳合法名稱或 `"none"` 時呼叫 `Brain.switch_project(chat_id, thread_id, name)`；回傳 `"usage"` 時回覆列出目前可用專案名稱的用法訊息，不呼叫 `Brain`；對應 Requirement "/project switch rebinds the current chat or topic session to a named enabled project"、"Invalid or missing /project switch name is rejected without mutating the session"。驗證：新的整合測試涵蓋「手動建的 topic（沒有既有 session）首次綁定專案」「已綁定專案的 topic 切換到另一個專案」「一般對話（`thread_id` 為空）切換」「無效名稱時現有 session 不受影響、也不改 `sessions` 任何欄位」四種情境。

## 4. 回歸驗證

- [x] 4.1 確認 `/project list`／`add`／`writable`／`system`／`remove`（走 `commands.run()`）與既有 `/agent`（`switch_agent()`）行為不受本次變更影響。驗證：既有測試維持通過，不修改既有斷言內容。
