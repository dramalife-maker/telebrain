## Context

`/task` 目前在 `commands.py` 的 `take_task()` 做純字串解析（回傳說明文字、`"usage"`、或 `None`），副作用在 `__main__.py` 的 `_open_task_topic()`：開一個 Telegram topic，呼叫 `Brain.open_thread_session()` 登記 session，回覆使用者「已開新 topic」。`Brain._ensure_slot()` 目前不論一般對話或 `/task` 開的 thread，一律用 `self._workdir`（telebrain 自己的固定空目錄）當 cwd，`upsert_session()` 寫入的 `project_id` 永遠是 `recorded.project_id if recorded else None`（新 session 一律 `None`）。

`projects` 表已有 `name`/`description`/`aliases`/`writable` 欄位，`Store.find_project(name)` 已可查表；`sessions` 表已有 `project_id` 欄位、`Store.upsert_session()`/`get_session()` 都已支援讀寫它——但目前沒有任何呼叫端把非 `None` 的 project 傳進去。`scheduler.py` 是唯一「cwd 依專案決定」的先例：`project_id` → `store.get_project()` → `project.path` 當 cwd，並用 `permissions.py` 的 `decide(Context(trigger=Trigger.SCHEDULE, writable=project.writable, ...))` 做權限判斷。`Brain._gate()` 則是另一套獨立邏輯：MCP 白名單一律放行、其餘只看全域 bypass，完全不理會 `project.writable`。

## Goals / Non-Goals

**Goals:**

- `/task` 的自由文字說明能比對到已註冊專案時，新 topic 的 session 使用該專案的路徑當 cwd。
- 該 thread 之後被動 resume 時，cwd 仍然依照 `sessions.project_id` 決定，不會落回固定工作目錄。
- 專案已知的 thread，非 MCP 白名單的動作（改檔、跑指令）依該專案的 `writable` 走 `permissions.py` 既有的 `decide()`／`Trigger.CHAT` 分支，而不是只看全域 bypass。
- `/task` 說明文字比對不到專案，或抽取呼叫本身失敗時，行為與現在完全一致（topic 照開、cwd 用工作目錄、`project_id=None`），不中斷、不報錯給使用者。
- 新 topic 開好後，使用者輸入的原句自動送進新 session 執行一輪，執行結果貼回新 topic。

**Non-Goals:**

- 不處理 `/task` 之外任何指令或一般對話的專案偵測——一般對話仍然只用固定工作目錄，`Brain._gate` 對它的行為不變。
- 不實作 `projects.aliases` 欄位的寫入介面；本次只讀，用來當 LLM 抽取的候選清單之一，寫入仍是後續工作。
- 不改變 `/project` 系列指令的行為，也不改 `scheduler.py` 既有的權限判斷邏輯。
- 不追求 LLM 抽取一定準確；抽不準的後果被設計成「回退成現有行為」，不是本次要解的問題。
- 不新增任何資料表或欄位；`sessions.project_id`、`projects` 相關欄位都已存在，本次只是接上既有欄位。

## Decisions

### 用 Brain 自己的 backend 開一次性 PLAN session 做專案抽取

不新增獨立的分類模型或規則引擎。`/task` 收到說明文字後，用 `self._backend.open_session(mode=SessionMode.PLAN, ...)` 開一個不登記進 `registry`、用完即關的 session，prompt 內容包含：目前 `projects` 表（`enabled=1`）的 `name`/`description`/`aliases` 清單、以及使用者的原始說明文字，要求回覆一段可解析的 JSON（例如 `{"project": "<name-or-null>", "title": "<濃縮標題>"}`）。用跟 `Brain.handle()` 相同的 `stream_buf` 收集手法拿到完整文字，再解析 JSON。

用 `PLAN` 而非 `ASK`：這次呼叫不需要、也不應該執行任何工具或觸發 `on_permission`，`PLAN` 語意上就是「不執行工具」，比開一個完整 `ASK` session 再靠 `_gate` 擋下所有動作更直接、也不會誤觸權限稽核。

替代方案：獨立寫死規則（子字串／相似度比對 `name`/`aliases`）。捨棄原因：使用者的用法是完整句子（「到 crm-tool 專案中，執行…」），要準確抓出專案指涉與濃縮標題，規則比對能覆蓋的情境有限，且濃縮標題本身就需要語意理解，遲早要引入語言模型，不如兩件事一次做掉。

### 解析失敗、專案不存在、或呼叫本身出錯都走同一個回退路徑

抽取 JSON 解析失敗、`project` 欄位為 `null`、或 `project` 欄位是字串但 `store.find_project()` 查無（含 LLM 幻覺出不存在的名稱），三種情況一律視為「沒有比對到專案」；連同 backend 呼叫本身拋例外（開 session 失敗、`prompt()` 逾時等），也用同一個 `except` 包起來回退。回退等於完全跳過本次新增邏輯：cwd 用 `self._workdir`、`project_id=None`、標題退回現有的「截斷前 128 字」規則，不回覆任何錯誤訊息給使用者、只記 log。

替代方案：抽取失敗時回覆使用者「看不出你要哪個專案」、不開 topic。捨棄原因：這會讓「幫使用者省一步」的功能，在準確率不足時反而變成擋路的關卡；現有行為（不指定專案、cwd 用工作目錄）本來就是合法、可用的路徑，回退比報錯更符合「不確定就退回已知安全行為」的原則。

### `_ensure_slot` 新增可選的 `project` 參數，決定 cwd 並寫回 `project_id`

`Brain._ensure_slot(chat_id, thread_id, project=None)`：`project` 非 `None` 時，`open_session`/`resume_session` 的 `cwd` 改用 `project.path`；`upsert_session()` 的 `project_id` 改傳 `project.id`（而不是永遠沿用 `recorded.project_id if recorded else None`）。resume 分支也要修改：如果 `recorded.project_id` 不是 `None`，用 `store.get_project(recorded.project_id)` 查回 `Project`，用它的 `path` 當 cwd——即使呼叫端這次沒有主動傳入 `project`（例如使用者在 topic 裡發了一則新訊息，不是重新打 `/task`），也要能從 `sessions` 表回推出正確 cwd。若 `store.get_project()` 因為專案被停用或刪除而回傳 `None`，視同該欄位失效，退回 `self._workdir`（不拋錯、不擋訊息）。

`open_thread_session()` 簽名同步加上 `project: Project | None = None`，轉呼叫 `_ensure_slot`。

替代方案：只在「新開 session」那個分支處理 cwd，resume 分支維持寫死 `self._workdir`。捨棄原因：這樣會出現「/task 剛開的時候能寫對的 cwd，但 process 重啟或 slot 過期後被動 resume 就靜默換回工作目錄」的不一致，使用者看不到任何提示,卻換了一個完全不同的工作目錄,是難以察覺的行為漂移。

### 用 `_gate_for(project)` closure 取代單一 `_gate` bound method，只在專案已知的 thread 上接 `decide()`

仿照現有 `_event_handler_for(chat_id, thread_id)` 的 per-slot closure 模式，新增 `_gate_for(project: Project | None) -> PermissionHandler`：
- `ask.title` 落在 `_allowed_titles`（MCP 白名單）：邏輯不變，一律放行。
- `project is None`：邏輯完全不變，等同目前的 `_gate`（只看全域 bypass）。
- `project is not None`：非白名單動作改用 `permissions.py` 的 `decide(Context(action=_ACTION_BY_KIND.get(ask.kind, Action.WRITE), trigger=Trigger.CHAT, writable=project.writable, is_self=False, in_scope=True, bypass=self._bypass_source()))`；`Decision.ALLOW` 放行，`Decision.ASK` 目前直接視為拒絕（本次不做「回聊天室問使用者 yes/no」的互動式詢問，那是更大的功能，超出本次範圍——`Decision.ASK` 出現時記 log、`add_audit_log`，回傳 `False`）。`is_self` 固定 `False`：`/task` 只能在已註冊的 `projects` 路徑之間選，不會選到 telebrain 自己的原始碼路徑。

`_ensure_slot` 依 `project` 參數決定要傳 `self._gate` 還是 `self._gate_for(project)` 給 `open_session`/`resume_session` 的 `on_permission`。

替代方案：直接改寫 `_gate` 本身,讓它從 `self._registry` 反查目前是哪個 (chat_id, thread_id) 的呼叫,再查對應 project。捨棄原因：`on_permission` 回呼本身不帶 (chat_id, thread_id) 這類上下文,要反查勢必要在 `_gate` 內部維護「目前是哪個 session 在呼叫」的隱含狀態,比直接用 closure 綁定當下已知的 project 更脆弱、更難測試。

### `/task` 開新 topic 後立刻執行原句，執行流程比照 `handle()`

`_open_task_topic()`（`__main__.py`）流程改成：先呼叫抽取，決定 `project`／`title`；用 `title` 開 topic；呼叫 `Brain.open_thread_session(chat_id, thread_id, project=project)` 拿到已登記的 slot；接著呼叫一個新的 `Brain` 方法（例如 `run_in_thread(chat_id, thread_id, text)`），內部邏輯與 `handle()` 一致（發送「…」佔位訊息、`slot.session.prompt(text)`、收集 `stream_buf`、逾時／例外處理、`edit` 成正式回覆），差別只在於 prompt 送的是 `/task` 後面的原句而不是 `_tag(msg) + msg.text`。原群組收到的 `/task` 回覆維持簡短確認（「已在目前群組開了新 topic」），不等待執行完成才回覆——執行結果只出現在新 topic 裡。

替代方案：重用 `handle()`,把「這是第一則訊息」偵測邏輯塞進去。捨棄原因：`handle()` 是處理一般聊天訊息的入口,強行加一個特例分支會讓兩種語意（一般對話 vs. `/task` 首次執行）糾在一起;抽成獨立方法讓兩條路徑各自單純。

## Implementation Contract

**行為（使用者可觀察）：**

- 使用者在群組打 `/task 到 <專案> 專案中，<任務描述>`，其中 `<專案>` 貼近某個已註冊 `projects.name`（或其 `aliases`）：
  - 新開一個 Telegram topic，標題是濃縮過的短標題（非原句截斷）。
  - 原群組收到一則簡短確認（如「已在目前群組開了新 topic（thread=…）。後續請在那個 topic 裡繼續說。」）。
  - 新 topic 裡出現「…」佔位訊息，隨後被 edit 成 agent 針對整句原始輸入（含「到 <專案> 專案中」那段）的執行結果；該 session 的 cwd 是該專案的 `path`。
  - 若該專案 `writable=0`，session 嘗試改檔或跑指令的動作會被拒絕（沿用 `decide()` 對 `writable=false` + `Trigger.CHAT` 的既有判斷：唯讀動作允許、寫入動作視 bypass 決定 ALLOW/ASK，ASK 在本次一律當拒絕處理）。
- 使用者打 `/task <任務描述>`，描述文字比對不到任何已註冊專案（或抽取失敗）：行為與變更前完全一致——topic 照開、cwd 是 telebrain 工作目錄、標題是描述文字截斷前 128 字、新 topic 裡一樣立刻執行原句（這點是本次新增的統一行為，即使沒有比對到專案也適用）。
- 使用者在既有的 `/task` topic 裡繼續發訊息（不是重新打 `/task`）：沿用該 topic 首次建立時記錄的 `project_id` 決定 cwd，即使中途 process 重啟、slot 過期而被動 resume。

**介面／資料形狀：**

- `Brain._ensure_slot(self, chat_id: str, thread_id: str | None, project: Store.Project | None = None) -> SessionSlot`
- `Brain.open_thread_session(self, chat_id: str, thread_id: str, project: Store.Project | None = None) -> None`
- 新增 `Brain.run_in_thread(self, chat_id: str, thread_id: str, text: str) -> None`：對已登記的 thread slot 執行一輪 `prompt(text)`，把佔位訊息 edit 成結果；邏輯對齊 `handle()`，但不接受 `IncomingMessage`，只接受純文字。
- 新增 `Brain._gate_for(self, project: Store.Project | None) -> PermissionHandler`：`project is None` 時行為等同現有 `_gate`；否則對非白名單動作套用 `permissions.decide()`。
- 新增（`brain.py` 內部）一個抽取函式，輸入使用者原句與 `projects` 候選清單，輸出 `(project: Store.Project | None, title: str)`；解析失敗或呼叫拋例外時回傳 `(None, <目前的 128 字截斷標題>)`。

**失敗模式：**

- 抽取 session 開啟失敗、`prompt()` 逾時或拋例外、JSON 解析失敗、`project` 欄位查無對應 `projects` 列：全部視為「無比對」，靜默回退，只寫 log，不回覆使用者任何錯誤訊息（沿用 proposal 裡「不中斷、不報錯」的決定）。
- `store.get_project(recorded.project_id)` 在 resume 時查無（專案被移除或停用）：視為 `project=None`，回退用 `self._workdir` 當 cwd，不擋訊息、不報錯。
- `decide()` 回傳 `Decision.ASK` 時，本次一律視為拒絕（回傳 `False` 給 `on_permission`），並記一筆 `audit_log`——跟 `_gate` 目前對「不在白名單、bypass 關閉」時的處理方式一致，只是判斷依據從「全域 bypass」換成「per-project `decide()`」。

**驗收標準：**

- 單元測試：`take_task()` 解析行為不變（`commands.py` 不動,測試沿用既有的 `tests/test_commands.py`）。
- 單元測試：抽取函式在「JSON 合法且 project 存在」「JSON 合法但 project 為 null」「JSON 合法但 project 字串查無」「呼叫拋例外」四種情況下,都回傳正確的 `(project, title)` 或回退值。
- 單元測試：`_ensure_slot` 在 `project` 非 `None` 時,`open_session`/`resume_session` 收到的 `cwd` 是 `project.path`,且 `upsert_session` 收到的 `project_id` 是 `project.id`。
- 單元測試：`_ensure_slot` 在 resume 分支、`recorded.project_id` 非 `None` 但呼叫端沒傳 `project` 時,仍能查回對應 `Project` 並用其 `path` 當 cwd。
- 單元測試：`_gate_for(project)` 在 `project.writable=True`／`False`、`bypass` 開／關 四種組合下,對非白名單 `edit`/`execute` 動作的放行結果符合 `permissions.decide()` 的既有真值表。
- 整合測試（比照現有 `tests/test_brain.py` / `tests/test_main.py` 風格）：`/task` 全流程,從指令文字到新 topic 收到執行結果的 edit,涵蓋「比對到專案」與「比對不到專案」兩條路徑。

**範圍邊界：**

- 範圍內：`/task` 指令的專案抽取、cwd 路由（含 resume）、writable 審查（僅限專案已知的 thread）、開 topic 後自動執行原句。
- 範圍外：`/project` 系列指令、`scheduler.py`、一般對話（`thread_id=None`）的 `_gate` 行為、`projects.aliases` 的寫入介面、`Decision.ASK` 的互動式使用者確認流程。

## Risks / Trade-offs

- [LLM 誤判專案（把描述誤配到錯的專案,而不是配不到）] → 抽取 prompt 明確要求「只有明顯提到已知專案名稱／別名時才回傳,不確定就回 null」，且抽取用的是同一顆 backend model,誤判機率與現有大腦對話的理解錯誤同量級,不特別放大;可觀察性上,`log.info` 記下比對到的 project 供事後檢查。
- [多開一次 LLM 呼叫,`/task` 回覆延遲增加] → 抽取用 `PLAN` 模式、不帶 MCP 工具、prompt 精簡（只有專案清單＋原句）,單次延遲預期遠低於正式執行任務的那一輪;可接受,因為使用者原本就要等新 topic 開完才能繼續。
- [`Decision.ASK` 直接當拒絕處理,寫入權限唯讀專案完全無法透過 `/task` 互動式取得授權] → 使用者仍可用既有的 `/project writable <名稱> on` 指令把專案切成可寫,不受影響;「聊天室內就地詢問是否允許」留給後續功能。
- [`_gate_for` 與既有 `_gate` 兩套邏輯並存,未來新增白名單規則時容易只改一邊] → 兩者共用同一份 `_allowed_titles` 判斷（沒有重複定義）,分歧只在「非白名單動作怎麼判」這一段,範圍很小;新增測試覆蓋兩邊的真值表,降低漏改風險。

## Migration Plan

不涉及資料庫遷移（`sessions.project_id`、`projects.aliases` 等欄位都已存在）。純程式行為變更,隨版本部署即生效;沒有需要保留的舊行為旗標,`/task` 舊有「不比對專案、開在工作目錄」的路徑本身就是新版的回退路徑,不需要 feature flag。
