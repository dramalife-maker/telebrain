## 1. `decide()` 支援 bypass

- [x] 1.1 在 `tests/test_permissions.py` 新增測試：`Context(bypass=True, is_self=True, trigger=CHAT, ...)` 與 `Context(bypass=True, writable=False, action=SHELL, trigger=CHAT, is_self=False, ...)` 兩種原本會 `Decision.ASK` 的情境，`bypass=True` 時 `decide()` 回傳 `Decision.ALLOW`；同時新增 `Context(bypass=True, in_scope=False)`、`Context(bypass=True, is_self=True, trigger=SCHEDULE)`、`Context(bypass=True, writable=False, action=WRITE, trigger=CHAT)` 三種案例，驗證即使 `bypass=True` 仍回傳 `Decision.DENY`（`action=WRITE` 在 `writable=False` 時無論任何 trigger 都是 `DENY`，不是 `ASK`），對應「Bypass converts ASK to ALLOW without affecting DENY」與「`is_self` 的 `ASK` 不設例外」；驗證：先確認這些測試在 `Context` 尚未有 `bypass` 欄位時失敗（紅燈，因 dataclass 沒有該欄位會直接 TypeError）。
- [x] 1.2 在 `src/telebrain/permissions.py` 的 `Context` 新增 `bypass: bool = False` 欄位，並在 `decide()` 中讓所有原本回傳 `Decision.ASK` 的分支在 `ctx.bypass` 為真時改回傳 `Decision.ALLOW`，`Decision.DENY` 的分支不受影響，使 1.1 的測試轉綠；驗證：`pytest tests/test_permissions.py` 全數通過。

## 2. Config 新增 `permissions.bypass_default`

- [x] 2.1 在 `tests/test_config.py` 新增測試：未提供 `permissions` 區塊時 `Config.permissions.bypass_default` 為 `False`；提供 `permissions: {bypass_default: true}` 時解析為 `True`，對應「Process restart resets bypass to its configured default」；驗證：先確認測試在 `Config` 尚無 `permissions` 欄位時失敗（紅燈）。
- [x] 2.2 在 `src/telebrain/config.py` 新增 `PermissionsConfig`（`bypass_default: bool = False`）並掛在 `Config.permissions`（預設 `Field(default_factory=PermissionsConfig)`），使 2.1 的測試轉綠；驗證：`pytest tests/test_config.py` 全數通過。

## 3. `/bypass` 指令解析

- [x] 3.1 在 `tests/test_commands.py` 新增測試：`take_bypass("/bypass on")` 回傳 `"on"`、`take_bypass("/bypass off")` 回傳 `"off"`、`take_bypass("/bypass")` 與 `take_bypass("/bypass foo")` 回傳 `"usage"`、`take_bypass("/project list")` 回傳 `None`，對應「User can toggle a global permission bypass via slash command」；驗證：先確認測試在 `commands.py` 尚無 `take_bypass` 時失敗（紅燈，`AttributeError`）。
- [x] 3.2 在 `src/telebrain/commands.py` 新增 `take_bypass(text: str) -> str | None` 函式（仿照既有 `take_reload` 的解析方式）與 `BYPASS_USAGE = "用法：/bypass on|off"` 常數，並在頂部 `USAGE` 文字加入 `/bypass on|off` 說明行，使 3.1 的測試轉綠；驗證：`pytest tests/test_commands.py` 全數通過。

## 4. `Executor` 整合 bypass：放行、狀態列標記、audit 標記

- [x] 4.1 在 `tests/test_executor.py` 新增測試：`Executor` 建構時傳入 `bypass_default=True`（或呼叫 `set_bypass(True)` 後）觸發一個原本會落入 `Decision.ASK` 的權限請求時，不呼叫 `chat.ask`（不詢問使用者）就直接放行，且最終 `_compose_report` 產出的文字包含 `[Bypass 允許]` 字樣；`bypass=False`（預設）時同一情境仍會呼叫 `chat.ask` 且沿用既有的 `[你允許]`/`[你拒絕]` 標記，對應「Bypass converts ASK to ALLOW without affecting DENY」與「Bypass state is visible during and after each run」；驗證：先確認測試在 `Executor` 尚未支援 `bypass_default`/`set_bypass` 時失敗（紅燈）。
- [x] 4.2 在 `tests/test_executor.py` 新增測試：呼叫 `_header(run_id, agent_name, reads, bypass=True)` 回傳的字串以 `⚠️ Bypass ·` 開頭；`bypass=False` 時維持原本格式不變，對應「Bypass state is visible during and after each run」與設計決策「狀態視覺提示：run 狀態列前綴 + audit 標記，不做彈窗或額外訊息」；驗證：先確認測試在 `_header` 簽章尚無 `bypass` 參數時失敗（紅燈）。
- [x] 4.3 在 `src/telebrain/executor.py` 的 `Executor` 新增記憶體狀態（`self._bypass: bool`，建構子新增 `bypass_default: bool = False` 參數）與 `set_bypass(value: bool) -> None` 方法（對應設計決策「bypass 旗標只存記憶體，不寫 DB」），`on_permission` 建構 `Context` 時帶入 `bypass=self._bypass`，並在判斷出的決策是因為 bypass 蓋掉原本的 `ASK` 時，把 `audit` 記錄標成 `[Bypass 允許]`；`_header` 簽章新增 `bypass: bool` 參數並在呼叫端傳入 `self._bypass`；使 4.1、4.2 的測試轉綠；驗證：`pytest tests/test_executor.py` 全數通過。

## 5. `App` 佈線：指令路由、開機初始化、啟動警告

- [x] 5.1 在 `tests/test_main.py` 新增測試：`_hello(config, interrupted)` 在 `config.permissions.bypass_default=True` 時輸出包含警告文字，`False`（含未設定）時不包含，對應「Process restart resets bypass to its configured default」；驗證：先確認測試在 `_hello` 尚未讀取 `permissions.bypass_default` 時失敗（紅燈）。
- [x] 5.2 在 `tests/test_commands.py` 的 `TestRouting`（`/reload` 路由測試所在位置，`App._route` 的既有 fixture 可比照擴充 `app._executor`）新增測試：模擬 `App._route` 收到 `/bypass on`、`/bypass off`、`/bypass`（缺參數）三種訊息，分別驗證會呼叫 `Executor.set_bypass(True)`、`set_bypass(False)`、都不呼叫並回覆 `commands.BYPASS_USAGE`，且這些訊息不會被轉給 `Brain.handle`，對應「User can toggle a global permission bypass via slash command」；驗證：先確認測試在 `_route` 尚未處理 `/bypass` 時失敗（紅燈，訊息會被誤轉給大腦或走 `commands.run` 回傳「不認得的指令」）。
- [x] 5.3 在 `src/telebrain/__main__.py` 的 `_hello()` 依 `config.permissions.bypass_default` 附加警告文字；`App.start()` 建構 `Executor` 時傳入 `bypass_default=self._config.permissions.bypass_default`，實作設計決策「`config.yaml` 的 `permissions.bypass_default` 直接決定開機初始值（非能力閘門）」——也就是這個欄位直接決定開機時 `Executor` 的初始 bypass 狀態，不是另外一個「能不能用 `/bypass` 指令」的閘門；若為 `True` 額外呼叫 `log.warning(...)`；`App._route` 比照 `/reload` 的處理方式呼叫 `commands.take_bypass(msg.text)`，回傳 `"on"`/`"off"` 時呼叫 `self._executor.set_bypass(...)` 並回覆確認文字，回傳 `"usage"` 時回覆 `commands.BYPASS_USAGE`；使 5.1、5.2 的測試轉綠；驗證：`pytest tests/test_main.py tests/test_commands.py` 全數通過。

## 6. 文件

- [x] 6.1 在 `config.example.yaml` 新增 `permissions` 區塊範例（含 `bypass_default` 欄位與註解說明其效果），對應「Documentation states bypass prerequisites and risk」；驗證：人工檢查 `config.example.yaml` 內容存在且格式與既有區塊一致。
- [x] 6.2 在 `README.md` 補充 `/bypass on|off` 指令用法、`permissions.bypass_default` 設定說明、以及開啟後會連 `is_self`（telebrain 改自己原始碼）都不再詢問的風險警語；驗證：人工檢查 README 對應段落內容正確。

## 7. `Executor` 公開讀取目前 bypass 狀態

- [x] 7.1 在 `tests/test_executor.py` 新增測試：`Executor(...).bypass` 在建構時 `bypass_default=True`/`False` 分別回傳 `True`/`False`；呼叫 `set_bypass(True)` 後 `.bypass` 立即回傳 `True`，對應設計「`Brain._gate` 依 `ask.kind` 分流，非 MCP kind 直接吃全域 bypass」的前置條件；驗證：先確認測試在 `Executor` 尚無 `bypass` 屬性時失敗（紅燈，`AttributeError`）。
- [x] 7.2 在 `src/telebrain/executor.py` 的 `Executor` 新增唯讀屬性 `bypass`（回傳 `self._bypass`），使 7.1 的測試轉綠；驗證：`pytest tests/test_executor.py` 全數通過。

## 8. `Brain._gate` 依 kind 分流，非 MCP 動作吃全域 bypass

- [x] 8.1 在 `tests/test_brain.py` 新增測試：對 `kind="other"` 的 `PermissionAsk`（既有 MCP 工具白名單情境），`_gate` 行為不受 bypass 來源回傳值影響（沿用既有白名單測試，額外驗證 bypass 來源回傳 `True` 時白名單外的 MCP 工具仍被拒絕）；對 `kind="execute"` 的 `PermissionAsk`，bypass 來源回傳 `True` 時 `_gate` 回傳 `True`（放行）、回傳 `False` 時 `_gate` 回傳 `False`（拒絕，且沿用既有的「大腦越權被拒」記錄），對應 spec 需求「Bypass also gates the brain's direct file and shell actions」的三個 scenario；驗證：先確認這些測試在 `Brain.__init__` 尚未支援 bypass 來源參數、`_gate` 尚未依 kind 分流時失敗（紅燈）。
- [x] 8.2 在 `src/telebrain/brain.py` 的 `Brain.__init__` 新增一個能讀到目前全域 bypass 值的參照參數（例如 `bypass_source: Callable[[], bool]`，預設值需讓既有呼叫端不必修改也能運作，例如 `lambda: False`）；`_gate` 依 `ask.kind` 分流：`kind == "other"` 沿用既有白名單邏輯不變，其他 kind 直接回傳 `self._bypass_source()` 的值（`True` 放行、`False` 走既有的拒絕與記錄路徑），使 8.1 的測試轉綠；驗證：`pytest tests/test_brain.py` 全數通過。
- [x] 8.3 在 `src/telebrain/__main__.py` 的 `App._start()` 建構 `Brain` 時傳入 `bypass_source=lambda: self._executor.bypass`（`Brain` 先於 `Executor` 建構，lambda 延遲讀取避免建構順序依賴，不需調整既有建構順序）；驗證：`pytest tests/test_main.py` 全數通過，且人工檢查 `_start()` 程式碼確認 `Brain` 建構時有帶入這個參數。

## 9. 端到端驗證

- [ ] 9.1 啟動本機 telebrain（`config.yaml` 的 `permissions.bypass_default` 先設 `false`），在允許的聊天室送出 `/bypass on`，交辦一個會觸發 `Decision.ASK` 的動作——對一個 `writable=false` 的專案送出會執行 shell 指令（`_ACTION_BY_KIND` 的 `execute` → `Action.SHELL`）的任務，注意不能用純檔案編輯任務，因為 `writable=false` 時 `Action.WRITE` 一律 `DENY` 不會落到 `ASK`——確認不再跳出允許/拒絕詢問、狀態訊息以 `⚠️ Bypass ·` 開頭、最終回報的 audit 裡出現 `[Bypass 允許]`；接著送出 `/bypass off`，重複同一動作確認恢復詢問，對應 worker 相關的 spec 需求的整體行為；驗證：手動 smoke test 觀察到上述行為，並在 commit message 記錄驗證結果。
- [ ] 9.2 同一次啟動（或另一次），直接在主對話（非任務 topic）跟大腦聊天，要求它做一件會觸發它自己嘗試 `execute`/`edit` 的事（例如「幫我看一下 telebrain 自己 repo 的 git remote」）：`/bypass off` 時確認大腦仍被拒絕、只能建議你自己派工或自己動手；`/bypass on` 時確認大腦能直接執行並把結果講出來，對應 spec 需求「Bypass also gates the brain's direct file and shell actions」；驗證：手動 smoke test 觀察到上述行為，並在 commit message 記錄驗證結果。
