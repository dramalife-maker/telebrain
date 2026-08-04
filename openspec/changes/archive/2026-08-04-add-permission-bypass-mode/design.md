## Context

`src/telebrain/permissions.py` 的 `decide()` 是純函式，依 `Context`（`action`、`trigger`、`writable`、`is_self`、`in_scope`）決定 `ALLOW` / `ASK` / `DENY`。`Decision.ASK` 只會在 `Trigger.CHAT` 下出現（`permissions.py:68`：非 CHAT 時直接 `DENY`，不會落到 `ASK`）；`executor.py` 的 `on_permission` 呼叫 `decide()`，`ASK` 的結果才會經由 `self._chat.ask(...)` 詢問使用者。

`brain.py` 的 `_gate` 是另一套跟 `decide()` 無關的白名單機制（大腦本身只能呼叫白名單內的 MCP 工具，例如 `project_propose`），不涉及檔案寫入或 shell 執行，因此不在本次變更範圍內。

本專案已有一個「記憶體狀態、process 重開重置、指令不進大腦」的先例：`/reload`（`brain-session-reload` capability）。`__main__.py::App._route` 對 `/reload` 特殊處理，不經過 `commands.run` 的 DB 寫入路徑。本次的 `/bypass` 指令比照同一種處理方式。

本設計的所有決策已透過 `/dev:grill-me` 訪談確認，包含使用者主動覆蓋建議、明確接受風險的部分（見下方 is_self 決策）。

## Goals / Non-Goals

**Goals:**

- 讓使用者用一個明確的指令，在需要連續交辦多個任務時，跳過原本逐次的 `Decision.ASK` 確認。
- 保留足夠的視覺提示（啟動警告、每個 run 的狀態標記）與事後可追溯性（audit 標記區分），降低「忘記關掉」的風險。
- 不影響任何 `Decision.DENY` 的情境。

**Non-Goals:**

- 不做閒置/計時自動關閉（已於訪談中討論並否決：process 重開即重置已足夠，且訪談中已加上持續視覺提示作為補償）。
- 不做二次確認流程（`/bypass on` 單行指令立即生效，比照 `/project writable` 的操作門檻）。
- **不做「大腦宣告目標專案」**：原本考慮過讓大腦能宣告一個已註冊專案、對該專案套用 `writable`/`is_self` 規則、並對宣告內容與實際動作做交叉驗證（走完整的 `permissions.decide()` Context），但這需要新的跨行程共享狀態（DB 新表）、新 MCP 工具、交叉驗證邏輯，複雜度遠超過使用者要的東西。使用者明確要求簡化成「bypass 開著大腦就能直接做，bypass 關著維持現狀」，不分專案、不做交叉驗證。`_gate` 因此不需要 `decide()`、不需要知道任何專案資訊，只需要讀全域 bypass 值。
- 不讓 `config.yaml` 的 `bypass_default` 變成能力閘門以外的東西以外——它就是直接的開機初始值，這是使用者在訪談中明確選擇的方向（見 Decisions），即使代表重開後可能不知不覺又回到 on。
- **`is_self` 不設例外**：bypass 開啟時，`is_self`（大腦改 telebrain 自己原始碼）的 `ASK` 一樣被視為 `ALLOW`。這是使用者在訪談中明確覆蓋建議、確認兩次的決定，設計上不做任何隱性防護把它排除在外。

## Decisions

### bypass 旗標只存記憶體，不寫 DB

比照 `/reload`；跟 `projects.writable`的持久化語意不同——`writable` 是「這個專案我長期信任」的宣告，`bypass` 是「這次先別問我」的短期授權，範圍又涵蓋 `is_self`，持久化的風險不成比例。

替代方案：寫進 `projects` 同一張表或新表持久化，跟 `writable` 對稱。訪談中否決：會讓一個容易被遺忘的旗標長期存在，且要新增 schema 遷移，複雜度不對稱地高。

### `config.yaml` 的 `permissions.bypass_default` 直接決定開機初始值（非能力閘門）

使用者在訪談中明確要求：`config.yaml` 能直接讓 bypass 開機就是 on，而不是只決定「能不能用 `/bypass` 指令」。因為這會讓「process 重開即重置」的安全網被 config.yaml 繞過，補償措施是開機時強制警告（log + 第一則聊天訊息），讓使用者不可能沒注意到。

替代方案：`bypass_default` 只當能力閘門（決定 `/bypass` 指令能不能用，開機一律 off）。這是訪談中原本建議的方向，但使用者最終選擇了直接設開機值的版本，並接受加上強制警告作為補償。

### `is_self` 的 `ASK` 不設例外

`permissions.py` 現有註解稱 `is_self` 是「硬編特例，不看 writable」，本來是這個專案裡風險分級最高、故意獨立於 `writable` 之外的閘門。原本建議 bypass 應該保留這個例外（`is_self` 永遠問），但使用者在訪談中兩次明確確認要讓 bypass 覆蓋它，理由是「全域一鍵，跳過所有 ASK」的原始需求就是要包含這個情境。

替代方案：`is_self` 永遠 `ASK`，不受 `bypass` 影響。訪談中兩輪確認後否決。

### 狀態視覺提示：run 狀態列前綴 + audit 標記，不做彈窗或額外訊息

沿用 `executor.py` 既有的 `_header`（重複編輯的狀態列）與 `audit` list（最終回報用的 `_compose_report`）兩個既有機制，各自加一個 bypass 分支，不新增獨立的通知或稽核子系統。成本低，且跟現有「使用者事後在聊天記錄裡看得到發生了什麼」的模式一致。

### `Brain._gate` 依 `ask.kind` 分流，非 MCP kind 直接吃全域 bypass

大腦背後的 agent CLI 本身就有 read/edit/execute 等工具（跟 worker 用的是同一套 ACP agent），目前全部被 `_gate` 擋下，因為 `_gate` 只認 MCP 工具白名單。新增分流：`ask.kind == "other"`（MCP 工具呼叫）維持現有白名單邏輯，不受 bypass 影響；其他 kind 直接看全域 bypass 值——`True` 就放行，`False` 就拒絕（沿用現有的拒絕與記錄行為）。不呼叫 `permissions.decide()`，因為沒有專案概念可以組 `Context`；`is_self`、`writable`、`in_scope` 這些欄位對大腦這條路徑沒有意義。

`Brain` 需要讀到跟 `Executor` 共用的同一個全域 bypass 值。因為 `App`（`__main__.py`）同時持有 `self._executor` 跟 `self._brain`，讓 `Brain` 建構時收一個能讀到目前 bypass 狀態的參照（例如一個 `Callable[[], bool]`，由 `App` 傳入 `lambda: self._executor.bypass` 或等效寫法），`_gate` 每次呼叫時即時讀取、不快取，確保 `/bypass` 切換立即對大腦下一次判斷生效。

替代方案（已否決，見上方 Non-Goals）：讓大腦宣告專案、走完整 `decide()` Context。

## Implementation Contract

**Behavior**：
- 使用者在允許的聊天室輸入 `/bypass on`，之後所有 CHAT 觸發的 worker run，只要 `permissions.decide()` 原本會回傳 `Decision.ASK`（含 `is_self`），一律視同 `Decision.ALLOW`，不再跳出允許/拒絕的詢問。`Decision.DENY` 的情境（`in_scope=False`、`is_self` + `SCHEDULE`、`writable=False` 時的 `WRITE`）完全不受影響，因為 bypass 只把 `ASK` 轉成 `ALLOW`，不觸碰 `DENY` 分支。
- 輸入 `/bypass off` 後，回到原本逐次詢問的行為。
- Process 重新啟動後，旗標重置為 `config.yaml` 的 `permissions.bypass_default`（未設定時為 `False`）。
- 若 `bypass_default` 為 `True`：啟動時 log 印出警告字串（例如 `"⚠️ bypass 模式由 config.yaml 開機啟用"`），且 `_hello()` 產生的第一則聊天訊息附加同樣的警告文字。
- Bypass 生效期間，每個 run 的狀態列（`_header` 產生的文字）以 `⚠️ Bypass · ` 開頭；`_compose_report` 的 audit 清單中，原本因為 `Decision.ASK` 被 bypass 轉成允許的項目標記為 `[Bypass 允許]`，跟使用者親自允許的 `[允許]` 區分；`Decision.ALLOW`（非 bypass 造成）與 `Decision.DENY` 的標記文字不變。

**Interface / data shape**：
- `src/telebrain/permissions.py`：`Context` 新增欄位 `bypass: bool = False`。`decide()` 邏輯：既有程式碼裡只有兩個分支會走到 `Decision.ASK`——`is_self` 且非 `SCHEDULE`；以及 `writable=False`、`action=SHELL`、`CHAT` 分支（`action=WRITE` 在 `writable=False` 時無論任何 trigger 都在更早的分支直接 `DENY`，從未到達 `ASK`）。在這兩個 `ASK` 分支，若 `ctx.bypass` 為 `True`，回傳 `Decision.ALLOW` 取代 `Decision.ASK`。所有 `Decision.DENY` 的分支（`in_scope=False`、`is_self`+`SCHEDULE`、`writable=False`+`WRITE`、`writable=False`+`SHELL`+`SCHEDULE`）維持不變，不檢查 `bypass`。
- `src/telebrain/executor.py`：`Executor` 新增可變狀態（例如 `self._bypass: bool`）與存取方法（例如 `set_bypass(value: bool) -> None`、`bypass` 屬性）。建構子新增 `bypass_default: bool = False` 參數，初始化 `self._bypass`。`on_permission` 建構 `Context` 時帶入 `bypass=self._bypass`。`_header` 簽章新增 `bypass: bool` 參數，`bypass=True` 時輸出以 `⚠️ Bypass · ` 開頭。`on_permission` 內：`Decision.ALLOW` 分支若 `decision is Decision.ALLOW and ctx.bypass and 原始判斷會是 ASK` 則寫入 `[Bypass 允許]`；否則沿用既有 `[允許]`／`[拒絕]` 標記（判斷「原始會是 ASK」的方式：`decide()` 回傳前，先用同一組 `Context` 但 `bypass=False` 算一次原始決策做比對，或由 `decide()` 直接回傳一個能分辨「因 bypass 而 ALLOW」的結果——實作時二擇一，以測試可讀性為準）。
- `src/telebrain/commands.py`：新增 `take_bypass(text: str) -> str | None`，仿照 `take_reload` 的介面：辨識 `/bypass on`、`/bypass off` 回傳 `"on"`／`"off"`；`/bypass`（缺參數或參數錯）回傳 `"usage"`；非 `/bypass` 指令回傳 `None`。新增 `BYPASS_USAGE = "用法：/bypass on|off"` 常數，並在 `USAGE` 文字裡補上這個指令。
- `src/telebrain/__main__.py`：`App._route` 比照 `/reload` 的分支，呼叫 `commands.take_bypass(msg.text)`；回傳 `"on"`/`"off"` 時呼叫 `self._executor.set_bypass(...)` 並回覆確認文字（需說明目前狀態）；回傳 `"usage"` 時回覆 `commands.BYPASS_USAGE`。`App.start()` 建構 `Executor` 時傳入 `bypass_default=self._config.permissions.bypass_default`；若該值為 `True`，額外呼叫 `log.warning(...)`。`_hello(config, interrupted)` 簽章不變（`config` 已經帶有 `permissions.bypass_default`），內部新增一行：`bypass_default` 為 `True` 時附加警告文字。
- `src/telebrain/config.py`：新增 `class PermissionsConfig(_Strict): bypass_default: bool = False`；`Config` 新增欄位 `permissions: PermissionsConfig = Field(default_factory=PermissionsConfig)`。
- `src/telebrain/executor.py`：`Executor` 新增唯讀屬性 `bypass`（回傳 `self._bypass`），讓外部能讀到目前的 bypass 狀態，不只是能 `set_bypass()`。
- `src/telebrain/brain.py`：`Brain.__init__` 新增一個能讀到目前全域 bypass 值的參照參數（例如 `bypass_source: Callable[[], bool]`）；`_gate` 依 `ask.kind` 分流（`"other"` 走既有白名單，其他 kind 直接呼叫 `self._bypass_source()` 放行或拒絕）。`__main__.py::App._start()` 目前先建構 `Brain` 再建構 `Executor`；傳給 `Brain` 的參照用 lambda（例如 `lambda: self._executor.bypass`）延遲到實際呼叫時才讀取 `self._executor`，不需要調換兩者的建構順序。

**Failure modes**：
- 沒有新增的錯誤路徑；`/bypass` 指令的參數錯誤（例如 `/bypass foo`）回傳既有風格的用法提示文字，不丟例外。
- `config.yaml` 沒有 `permissions` 區塊時，`PermissionsConfig` 的預設值（`bypass_default=False`）生效，行為等同今天（無 bypass）。

**Acceptance criteria**：
- `tests/test_permissions.py` 新增案例：對每個原本回傳 `Decision.ASK` 的 `Context`（`is_self=True, trigger=CHAT`；`writable=False, action=SHELL, trigger=CHAT, is_self=False`），加上 `bypass=True` 後 `decide()` 回傳 `Decision.ALLOW`；`Decision.DENY` 的案例（`in_scope=False`；`is_self=True, trigger=SCHEDULE`；`writable=False, action=WRITE`；`writable=False, action=SHELL, trigger=SCHEDULE`）即使 `bypass=True` 依然回傳 `Decision.DENY`。
- `tests/test_commands.py` 新增案例驗證 `take_bypass("/bypass on")` 回傳 `"on"`、`take_bypass("/bypass off")` 回傳 `"off"`、`take_bypass("/bypass")` 回傳 `"usage"`、`take_bypass("/project list")` 回傳 `None`。
- `tests/test_executor.py` 新增案例：`Executor` 在 `bypass=True` 時，對一個原本會 `ASK` 的權限請求直接放行（不呼叫 `chat.ask`），且 `_compose_report` 產出的文字包含 `[Bypass 允許]`；`bypass=False` 時行為不變（沿用既有測試）。另新增案例驗證 `_header(..., bypass=True)` 輸出以 `⚠️ Bypass ·` 開頭。
- `tests/test_config.py` 新增案例驗證 `Config` 未提供 `permissions` 區塊時 `bypass_default` 為 `False`；提供 `permissions: {bypass_default: true}` 時正確解析為 `True`。
- `tests/test_main.py` 新增案例驗證 `bypass_default=True` 時 `_hello()` 輸出包含警告文字。`tests/test_commands.py` 的 `TestRouting`（`/reload` 路由測試所在位置）新增案例驗證 `take_bypass` 回傳 `"on"`/`"off"` 時 `App._route` 呼叫對應的 `Executor.set_bypass`。
- `tests/test_brain.py` 新增案例：`_gate` 對 `kind="other"`（MCP 工具）沿用既有白名單行為不變，不受 bypass 值影響；對非 `"other"` 的 kind（例如 `"execute"`），bypass 來源回傳 `True` 時放行、回傳 `False` 時拒絕（沿用既有的越權記錄行為）。

**Scope boundaries**：
- In scope：`permissions.py`、`commands.py`、`executor.py`、`brain.py`（`_gate` 的 kind 分流與 bypass 讀取，不含 MCP 工具白名單邏輯本身）、`config.py`、`__main__.py` 的 bypass 相關邏輯與對應測試；`config.example.yaml`、`README.md` 文件更新。
- Out of scope：`brain.py` 既有的 MCP 工具白名單機制本身（`_allowed_titles` 判斷邏輯不變）；讓大腦宣告目標專案、跨專案的 `writable`/`is_self` 區分、交叉驗證（已於 Non-Goals 說明並否決）；`Decision.DENY` 邏輯的任何變更；持久化 bypass 狀態；逾時自動關閉；二次確認流程。

## Risks / Trade-offs

- [Risk] `is_self` 不設例外，代表 bypass 開啟時大腦可以無人監督地修改 `permissions.py` 本身 → Mitigation：這是使用者在訪談中明確接受的風險，透過強制的啟動警告、持續的 run 狀態標記、以及 `[Bypass 允許]` 的 audit 區分，把「這個 run 是在無人把關的狀態下執行」的事實盡可能地攤在使用者眼前，讓風險至少是可觀察、可事後追溯的，而不是靜默發生。
- [Risk] `config.yaml` 的 `bypass_default=true` 可能被遺忘在設定檔裡，每次重開都悄悄啟用 → Mitigation：強制的啟動 log 警告與第一則聊天訊息警告，只要使用者看過任何一次啟動就會知道；這是使用者在訪談中明確選擇接受、並要求加上警告作為補償的取捨。
- [Risk] `on_permission` 需要判斷「這個 ALLOW 是不是因為 bypass 蓋掉了原本的 ASK」才能決定 audit 要標 `[允許]` 還是 `[Bypass 允許]`，若實作時用「重算一次 bypass=False 的決策」來判斷，等於 `decide()` 在 bypass 生效時被呼叫兩次 → Mitigation：`decide()` 是純函式、無 I/O，重算成本可忽略；Implementation Contract 已保留「或由 decide() 直接回傳可分辨的結果」作為替代實作方式，交由實作階段依測試可讀性決定，不影響外部行為。
