## 1. `commands.py`：`--agent` flag 解析與驗證

- [x] 1.1 依設計決策「`commands.py` 的 `take_task()` 改回傳結構化結果，並直接驗證 agent 名稱」與「`--agent <名稱>` 必須緊接在 `/task` 之後；`description` 一律是扣除該 flag 後的文字」，`take_task()` 改簽名為 `take_task(text: str, agent_names: Collection[str]) -> TaskCommand | Literal["usage"] | None`（新增 `TaskCommand` NamedTuple：`agent: str | None`、`description: str`）：`--agent <名稱>` 只在緊接 `/task` 之後被辨識並消耗；`<名稱>` 不在 `agent_names` 時回傳 `"usage"`；沒有 `--agent` 時 `agent=None`；對應 Requirement "/task can select which agent executes the new topic's session" 與 "An invalid or disabled --agent name is rejected without opening a topic"。驗證：新測試涵蓋「無 `--agent`」「合法 `--agent`」「不合法/停用的 `--agent`」「`--agent` 沒接值」「`--agent` 出現在非緊接 `/task` 位置（視為描述的一部分）」五種輸入，斷言回傳值與型別。

## 2. `Brain`：多 backend 支援與 `_ensure_slot` 的 `agent_name` 參數

- [x] 2.1 依設計決策「`Brain` 建構時額外接收完整的 `backends: Mapping[str, AgentBackend]`，`self._backend`／`self._agent_name` 變成「預設 agent」的角色」，`Brain.__init__` 新增 `backends` 參數，`_ensure_slot()` 新增可選 `agent_name: str | None = None` 參數：非 `None` 且存在於 `backends` 時，`open_session`/`resume_session` 用 `backends[agent_name]`，`model`/`effort` 用 `self._catalog[agent_name].model`/`.effort`，`upsert_session` 的 `agent` 欄位用該名稱；對應 Requirement "/task can select which agent executes the new topic's session"。驗證：新測試斷言傳入合法 `agent_name` 後，backend／model／effort／`upsert_session` 收到的 `agent` 皆對應該 agent 的 `config.agents` 設定。
- [x] 2.2 依設計決策「`sessions.agent` 在 resume 時被真正讀回，決定 backend／model／effort；agent 失效時回退預設 agent」，`_ensure_slot()` 的 resume 分支改用 `effective_agent = agent_name if agent_name is not None else recorded.agent`；`effective_agent` 不在 `self._backends` 時回退用 Brain 預設 agent 的 backend／model／effort；對應 Requirement "Resuming an agent-scoped thread session re-derives backend and model/effort from the persisted agent" 與 "An agent removed or disabled before resume falls back to the brain's default agent"。驗證：新測試分別涵蓋「`recorded.agent` 仍 `enabled`」與「`recorded.agent` 已被移除或停用」兩種情境，斷言 `resume_session()` 收到的 backend／model／effort，以及訊息仍被正常處理（未被擋下）。
- [x] 2.3 `Brain.open_thread_session` 簽名加上 `agent_name: str | None = None` 並原樣轉呼叫 `_ensure_slot`；對應 Requirement "/task can select which agent executes the new topic's session"。驗證：新測試斷言呼叫 `open_thread_session(chat_id, thread_id, agent_name=a)` 時，`a` 會被轉呼叫進 `_ensure_slot`。

## 3. 抽取與執行文字排除 `--agent` flag

- [x] 3.1 確認 `Brain.extract_task()` 收到的 `description` 是 `commands.take_task()` 回傳的 `TaskCommand.description`（已扣除 `--agent` flag），且抽取用的一次性 session 一律用 Brain 預設 backend、不受 `--agent` 影響；對應 MODIFIED Requirement "/task extracts a matching project and a condensed title from free text"。驗證：新測試涵蓋 Scenario "Extraction input excludes the --agent flag"，斷言送進抽取 prompt 的文字不含 `--agent <名稱>`，且抽取 session 開啟時使用的 backend 是 Brain 預設值。
- [x] 3.2 確認 `Brain.run_in_thread()` 收到並送進 `session.prompt()` 的文字同樣是扣除 `--agent` flag 後的 `description`；對應 MODIFIED Requirement "/task auto-executes the original description in the newly opened session"。驗證：新測試涵蓋 Scenario "Execution prompt excludes the --agent flag"，斷言 `prompt()` 收到的文字不含 `--agent <名稱>`。

## 4. `__main__.py` 整合

- [x] 4.1 `_route()` 改呼叫 `commands.take_task(msg.text, self._config.enabled_agents())`，依回傳型別分派：`TaskCommand` → 呼叫 `_open_task_topic` 並把 `agent` 一併帶入 `Brain.open_thread_session`／`Brain.run_in_thread` 所在的執行路徑；`"usage"` → 回一則列出目前可用 agent 名稱的 usage 錯誤，不開 topic；`None` → 維持原本「不是 task 指令」的分派；對應 Requirement "/task can select which agent executes the new topic's session" 與 "An invalid or disabled --agent name is rejected without opening a topic"。驗證：新的整合測試（比照 `tests/test_main.py` 風格）涵蓋「合法 `--agent`」「不合法 `--agent`」「無 `--agent`」三條路徑，斷言合法時新 topic 用指定 backend 執行、不合法時不開 topic 且回覆列出可用 agent、無 flag 時行為與變更前一致。

## 5. 回歸驗證

- [x] 5.1 確認 `task-project-routing` 既有的專案抽取與 writable 審查行為不受本次變更影響。驗證：既有 `tests/test_brain.py`／`tests/test_main.py` 對應測試維持通過，不修改既有斷言內容。
- [x] 5.2 確認一般對話（`thread_id=None`）與非 `/task` 開出的 thread，其 agent 選擇維持用 Brain 預設 agent，不受 `backends` 參數新增影響。驗證：既有 `tests/test_brain.py` 測試維持通過，不修改既有斷言內容。
