## Context

`/task` 目前的實作（`task-project-routing` 已 apply）：`commands.py` 的 `take_task()` 把 `/task` 之後的全部 token 原樣接回當描述字串，不做任何驗證；`__main__.py` 的 `_open_task_topic()` 呼叫 `Brain.extract_task(description)` 做專案抽取、`Brain.open_thread_session(chat_id, thread_id, project=project)` 開 session、再用 `asyncio.create_task` 背景呼叫 `Brain.run_in_thread(chat_id, thread_id, description)` 執行原句。

`Brain` 目前只綁定一個固定 backend（`self._backend`，建構時傳入 `self._backends[brain_agent]`）與一個固定 `self._agent_name`；`_ensure_slot()` 不論新開或 resume，一律呼叫 `self._backend.open_session()`／`self._backend.resume_session()`，`model`/`effort` 也一律用 `self._config.model`/`self._config.effort`（`BrainConfig` 上的值）。`upsert_session()` 每次都寫 `agent=self._agent_name`，但沒有任何地方讀回這個欄位——`sessions.agent` 是死資料。

`App`（`__main__.py`）本身已經有 `self._backends: dict[str, AgentBackend]`（`_build_backends(config)` 建出所有 `enabled` 的 agent），也已經傳給 `Scheduler` 使用（`scheduler.py` 依 `row["agent_type"]` 從這個 dict 挑 backend）。`Brain` 建構時只拿到單一 backend，沒有拿到整個 dict。`Brain._catalog`（即 `agent_catalog: Mapping[str, AgentConfig]`）已經存在，目前只用在 `_briefing()` 裡列出可派工 agent 名單。

## Goals / Non-Goals

**Goals:**

- `/task --agent <名稱> <描述>` 能指定新 topic session 要用哪個 `config.agents` 裡已註冊、`enabled` 的 agent。
- 指定的 agent 決定該 session 的 backend、model、effort（用該 agent 自己在 `config.agents` 裡的設定）。
- `sessions.agent` 從「只寫不讀」變成 resume 時真正用來決定 backend／model／effort。
- 指定的 agent 之後從設定移除或停用，resume 時靜默回退用 Brain 預設 agent，不擋訊息。
- `--agent <名稱>` 不是合法、已啟用的 agent 時，`/task` 確定性拒絕、不開 topic。

**Non-Goals:**

- 不改變一般對話（`thread_id=None`）或非 `/task` 開出的 thread 的 agent 選擇邏輯——那些一律維持用 Brain 預設 agent，不受本次影響。
- 不改變 `scheduler.py` 既有的 `agent_type`/`agent_model` 邏輯。
- 不新增「執行到一半換 agent」的能力；agent 只在 `/task` 開新 topic 的當下決定一次，之後這個 thread 的所有訊息都固定用同一個 agent（跟現在 `project_id` 固定在 thread 上的模式一致）。
- 不驗證 `--agent` 指定的 agent 是否真的「適合」這個任務（例如比對 `AgentConfig.good_at`）；只驗證名稱存在且 `enabled`。

## Decisions

### `commands.py` 的 `take_task()` 改回傳結構化結果，並直接驗證 agent 名稱

`take_task()` 目前直接回傳描述字串（或 `None` 表示不是 `/task`），沒有「usage 錯誤」的中間狀態。新增 `--agent <名稱>` 後，需要一個能表達「指令格式沒錯，但 agent 名稱不合法」的狀態，且不能跟使用者的描述文字字面上的 "usage" 混淆。改成回傳一個 `TaskCommand`（`NamedTuple`：`agent: str | None`、`description: str`）或維持沿用既有的 sentinel 慣例、但改用一個不會跟合法描述撞名的物件，而不是繼續用裸字串。`take_task()` 新增 `agent_names: Collection[str]` 參數（呼叫端傳入 `config.enabled_agents()` 的 keys），`--agent <名稱>` 不在其中時回傳 usage 錯誤（沿用 `take_reset`/`take_bypass` 現有的 `"usage"` 字串 sentinel 慣例，因為這裡沒有「合法值恰好等於 'usage'」的歧義——回傳型別本身已經跟合法情況的型別不同，不會混淆）。

替代方案：驗證留到 `Brain`／`__main__.py` 那一層，`take_task()` 只負責抽出 `agent` 字串。捨棄原因：`commands.py` 檔頭明講「`/` 開頭由這裡確定性解析」，agent 名稱合法性是純設定檔查表、不需要 I/O 或大腦，跟現在 `/project writable` 需要查 DB 不同——這裡的驗證資料（`config.agents`）在 App 啟動時就已經是靜態、記憶體內的，讓 `take_task()` 直接驗證跟現有「指令層確定性解析」的原則更一致，也讓「usage 錯誤」在指令層就能決定,不用等 `Brain`。

### `Brain` 建構時額外接收完整的 `backends: Mapping[str, AgentBackend]`，`self._backend`／`self._agent_name` 變成「預設 agent」的角色

`Brain.__init__` 新增 `backends: Mapping[str, AgentBackend]` 參數（`__main__.py` 傳入既有的 `self._backends` dict，不用另外建立）。原本的 `backend`／`agent_name` 參數維持，語意改為「當沒有指定 agent 時使用的預設 backend／名稱」（對應一般對話、`extract_task()` 的抽取 session、以及 `/task` 沒帶 `--agent` 時）。`_ensure_slot()` 新增 `agent_name: str | None = None` 參數：非 `None` 時，用 `self._backends[agent_name]` 決定 backend，`model`/`effort` 改用 `self._catalog[agent_name].model`/`.effort`；`None` 時行為完全不變（維持 `self._backend`／`self._config.model`/`self._config.effort`）。

替代方案：讓 `Brain` 持有多個子物件、每個 agent 一個「mini brain」。捨棄原因：現有的 `_ensure_slot`／`_gate_for` 已經用「依參數決定要用哪個依賴」的 closure／條件式模式（`project` 就是先例），沿用同一個模式處理 `agent_name` 最省事，也不用重新設計 `SessionRegistry`／`SessionSlot` 的結構。

### `sessions.agent` 在 resume 時被真正讀回，決定 backend／model／effort；agent 失效時回退預設 agent

`_ensure_slot()` 的 resume 分支比照現有 `project`／`effective` 的寫法：`effective_agent = agent_name if agent_name is not None else recorded.agent`（`recorded` 來自 `store.get_session()`）；若 `effective_agent not in self._backends`（agent 被移除或停用，`_build_backends()` 只收 `enabled` 的），視同未指定，回退用 `self._agent_name`／`self._backend`／`self._config.model`/`effort`。`upsert_session()` 寫入的 `agent` 欄位，改成寫 `effective_agent`（而不是永遠 `self._agent_name`）。

替代方案：agent 失效時直接讓 `resume_session()` 失敗，交給既有「resume 失敗就開新 session」的回退機制處理，開新時仍用失效的 agent 名稱去查會再次失敗。捨棄原因：`self._backends` 在查找 backend 這一步就會 `KeyError`，不會走到 `resume_session()` 就先炸掉；必須在查 backend 之前就先確認 `agent_name` 有效，邏輯上跟「查無 project 就回退工作目錄」的既有防呆同一層級，不該讓它變成一個未捕捉的例外。

### `--agent <名稱>` 必須緊接在 `/task` 之後；`description` 一律是扣除該 flag 後的文字

`take_task()` 的 token 掃描邏輯：`parts[1]`／`parts[2]` 依序檢查是否為 `--agent` 加一個值；符合就消耗這兩個 token，剩餘 token 才是描述；不符合（`--agent` 出現在其他位置、或描述文字本身包含這個子字串）一律當成描述的一部分，不特別處理。送進 `Brain.extract_task()` 做專案抽取、以及送進 `Brain.run_in_thread()` 執行的文字，都是這個「扣除 flag 後」的 `description`，不含 `--agent <名稱>` 本身。

替代方案：允許 `--agent` 出現在描述中任意位置，用掃描方式抽取。捨棄原因：跟 grill-me 討論時已確認的方向一致——任意位置掃描在描述文字本身恰好包含 `--agent` 字面時會誤判，緊接在 `/task` 後面語意明確、解析最簡單。

## Implementation Contract

**行為（使用者可觀察）：**

- `/task --agent cursor 到 crm-tool 專案中，執行 crm 更新流程`，且 `cursor` 是 `config.agents` 裡 `enabled: true` 的 key：新開的 topic session 用 `cursor` 對應的 backend、其 `config.agents.cursor.model`／`.effort`；`sessions` 表該筆 `agent` 欄位是 `"cursor"`；後續在該 topic 裡的訊息（含這次自動執行）都用同一個 backend。
- `/task --agent nope <描述>`，`nope` 不在 `config.agents` 或 `enabled: false`：`/task` 回一則 usage 錯誤（附上目前可用 agent 清單），不開新 topic，`description` 之後的文字完全不會被執行。
- `/task <描述>`（不帶 `--agent`）：行為與 `task-project-routing` 完成後的既有行為一致，用 Brain 預設 agent。
- 使用者在一個先前用 `--agent cursor` 開的 topic 裡繼續發訊息，process 期間曾重啟或 slot 過期而被動 resume：resume 仍然用 `cursor` 的 backend／model／effort，不會落回 Brain 預設 agent（除非 `cursor` 這時已經從設定移除或停用）。
- 若 `cursor` 在 resume 當下已經從 `config.agents` 移除或 `enabled: false`：resume 改用 Brain 預設 agent 的 backend／model／effort，不擋、不回錯誤給該筆觸發訊息。

**介面／資料形狀：**

- `commands.take_task(text: str, agent_names: Collection[str]) -> TaskCommand | Literal["usage"] | None`，其中 `TaskCommand`（新的 `NamedTuple`）有 `agent: str | None` 與 `description: str` 兩個欄位；`None` 表示不是 `/task` 指令；`"usage"` 表示指令格式或 agent 名稱有誤。
- `Brain.__init__` 新增 `backends: Mapping[str, AgentBackend]` 參數。
- `Brain._ensure_slot(chat_id, thread_id, project=None, agent_name=None) -> SessionSlot`：`agent_name` 非 `None` 且存在於 `backends` 時決定 backend／model／effort；否則（含 `None`、或該名稱不在 `backends` 裡）回退 Brain 預設 agent。
- `Brain.open_thread_session(chat_id, thread_id, project=None, agent_name=None) -> None`：轉呼叫 `_ensure_slot`。
- `__main__.py` 的 `_route()` 呼叫 `commands.take_task(msg.text, self._config.enabled_agents())`（或等價的 agent 名稱集合），依回傳型別分派：`TaskCommand` → 走原有 `_open_task_topic` 流程（多帶 `agent=parsed.agent`）；`"usage"` → 回 usage 錯誤文字；`None` → 不是 task 指令。

**失敗模式：**

- `--agent <名稱>` 名稱不存在或未啟用：`commands.take_task()` 回傳 `"usage"`，`__main__.py` 直接回usage 錯誤文字給使用者，不開 topic、不呼叫 `Brain` 任何方法。
- resume 時 `sessions.agent` 記錄的名稱不在目前 `self._backends`：視同未指定，靜默回退 Brain 預設 agent；不擋觸發訊息、不回錯誤。
- 其餘既有失敗模式（extraction 失敗、project 查無等）不變。

**驗收標準：**

- 單元測試：`take_task()` 在「無 `--agent`」「合法 `--agent`」「不合法 `--agent`」「`--agent` 沒接名稱」「`--agent` 出現在非緊接 `/task` 位置（視為描述文字的一部分）」五種輸入下的回傳值符合上述介面定義。
- 單元測試：`_ensure_slot()` 在 `agent_name` 指向有效 agent 時，`open_session`/`resume_session` 收到的 backend、`model`、`effort` 對應到該 agent 的 `config.agents` 設定；`upsert_session` 收到的 `agent` 是該名稱。
- 單元測試：`_ensure_slot()` 的 resume 分支在 `recorded.agent` 已不在 `self._backends` 時，回退用 Brain 預設 agent 的 backend／model／effort，且訊息仍被正常處理。
- 整合測試（比照 `tests/test_main.py`）：`/task --agent <合法名稱> <描述>` 全流程，斷言新 topic 的執行確實走了指定 agent 的 backend（可用測試替身斷言呼叫參數）；`/task --agent <不合法名稱> <描述>` 全流程，斷言沒有開新 topic、沒有呼叫任何 backend。

**範圍邊界：**

- 範圍內：`/task` 指令的 `--agent` flag 解析、驗證、backend／model／effort 選擇、`sessions.agent` 的讀寫與 resume 回退。
- 範圍外：一般對話的 agent 選擇、`scheduler.py`、`/project` 系列指令、專案抽取／writable 審查（`task-project-routing` 既有邏輯不變）。

## Risks / Trade-offs

- [使用者用 `--agent` 指定的 backend 實際不支援某些操作（例如缺少特定工具），任務執行到一半才發現] → 超出本次範圍；`AgentConfig.good_at` 欄位已存在但本次不做自動比對，留給使用者自行判斷要指定哪個 agent。
- [Brain 現在要持有整個 `backends` dict，物件責任變重] → `backends` 本來就是 `App` 已經建好、傳給 `Scheduler` 的同一份 dict，`Brain` 只是多接一個既有物件的參照，沒有新增建構邏輯或資源。
- [`sessions.agent` 從死資料變成真正影響行為的欄位，過去累積的舊資料若曾經寫入不存在的 agent 名稱（理論上不會，因為一直都寫 `self._agent_name`）] → 現有資料只可能是 Brain 當時的預設 agent 名稱，只要該名稱在目前設定裡仍是 `enabled`，行為不變；不 `enabled` 則走新增的「回退預設 agent」路徑，不會出錯。

## Migration Plan

不涉及資料庫遷移（`sessions.agent` 欄位已存在）。純程式行為變更，隨版本部署即生效；`/task` 不帶 `--agent` 的既有用法完全不受影響，不需要 feature flag。
