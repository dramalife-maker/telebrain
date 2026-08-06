## 1. 指令解析：`/agent <名稱>`

- [x] 1.1 依設計決策「新增 commands.take_agent，語意對齊 take_reset 與 take_task 的驗證層」，新增 `take_agent(text, agent_names) -> str | Literal["usage"] | None` 與 `agent_usage(agent_names) -> str`：合法 enabled 名稱回傳該字串、缺參數或不在集合回 `"usage"`、非 `/agent` 回 `None`；對應 Requirement "Invalid or missing /agent name is rejected without mutating the session"。驗證：新測試涵蓋合法名稱、未知名稱、缺參數、`/agent@Bot`、非 agent 指令五類，斷言回傳值與 usage 文案含可用 agent 清單。

## 2. Brain：切換並重建 session、保留 project_id

- [x] 2.1 依設計決策「Brain.switch_agent 關 slot 後帶 agent_name 再開且不 delete_session」，實作 `switch_agent`：忙碌則 cancel → `_close_slot` → 強制以新 agent `open_session`（不 resume 舊 ACP）→ `upsert_session` 寫新 `agent`／新 `acp_session_id`、保留既有 `project_id`；對應 Requirement "/agent switches the current chat or topic session to a named enabled agent"。驗證：新測試斷言新 session 走指定 backend／model／effort，且 `sessions.agent` 為新名稱，過程未呼叫 `delete_session`。
- [x] 2.2 切換時保留既有 `project_id` 與專案 cwd；對應 Requirement "Switching agent preserves the project binding"。驗證：新測試先建立帶 `project_id` 的 session，呼叫 `switch_agent` 後斷言 `project_id` 不變、`open_session` 的 cwd 仍為該專案 path。

## 3. App 路由串接

- [x] 3.1 依設計決策「main route 旁路 take_agent 優先於 commands.run」，`__main__._route` 加入 `take_agent`：`"usage"` → `agent_usage(...)` 且不呼叫 Brain；合法名稱 → `Brain.switch_agent(conversation_id, thread_id, name)`；對應 Requirement "/agent switches the current chat or topic session to a named enabled agent" 與 "Invalid or missing /agent name is rejected without mutating the session"。驗證：整合測試涵蓋 topic 與一般對話兩種成功路徑，以及非法名稱不開關 session、不開新 topic。

## 4. 回歸

- [x] 4.1 確認 `/reset`、`/task --agent`、一般對話預設 agent 行為不受影響。驗證：既有 `tests/test_commands.py`、`tests/test_brain.py`、`tests/test_main.py` 相關測試維持通過。
