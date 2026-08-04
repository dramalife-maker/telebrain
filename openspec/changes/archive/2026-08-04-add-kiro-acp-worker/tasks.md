## 1. Profile 定義與設定驗證

- [x] 1.1 在 `tests/test_profiles.py` 新增測試，驗證 `PROFILES["kiro"]` 存在且符合 design 決策「Kiro profile：不呼叫 authenticate（比照 Claude Code，而非 Cursor）」（`auth_method_id` 為 `None`）、「mode_ids 對應：`ASK -> "kiro_default"`、`PLAN -> "kiro_planner"`」（`mode_ids` 對應 `{ASK: "kiro_default", PLAN: "kiro_planner"}`）、「resume_kind：`"load_session"`」（`resume_kind` 為 `"load_session"`），對應 spec 需求「Profile owns auth, resume, and mode mapping」的 Kiro 相關 scenario；驗證：先確認此測試在尚未新增 `KIRO` 常數時失敗（紅燈）。
- [x] 1.2 在 `src/telebrain/agents/profiles.py` 新增 `KIRO` `AgentProfile` 常數並加入 `PROFILES` dict，使 1.1 的測試轉綠；驗證：`pytest tests/test_profiles.py` 全數通過。
- [x] 1.3 在 `tests/test_config.py` 新增測試，驗證 `AgentConfig(profile="kiro", ...)` 能通過驗證（不丟 `ValidationError`）；驗證：先確認此測試在 `profile` 欄位 Literal 尚未擴充時失敗（紅燈）。
- [x] 1.4 在 `src/telebrain/config.py` 把 `AgentConfig.profile` 的 `Literal["claude-code", "cursor"]` 擴充為包含 `"kiro"`，使 1.3 的測試轉綠；驗證：`pytest tests/test_config.py` 全數通過。

## 2. Backend 建構與啟停行為

- [x] 2.1 在 `tests/test_main.py` 新增測試，驗證設定中有 `enabled: true` 的 `kiro` agent 時，backend 建構邏輯會用 `KIRO` profile 建出對應 `AcpBackend`；並驗證 `enabled: false` 時該 agent 不出現在建出的 backend 清單中，對應 spec 需求「Kiro CLI can be configured as an enabled worker」的兩個 scenario（Enabled kiro agent appears in dispatchable agents / Disabled kiro is omitted）；驗證：先確認此測試在 1.2、1.4 完成前因未知 profile 名稱而失敗（紅燈）。
- [x] 2.2 視 2.1 執行結果確認 `__main__.py` 既有的 `get_profile(agent.profile)` 泛用邏輯是否已足以使測試轉綠；若不足，修改 backend 建構邏輯直到通過；驗證：`pytest tests/test_main.py` 全數通過。

## 3. 文件

- [x] 3.1 在 `config.example.yaml` 新增（註解掉的）`kiro` agent 設定範例，欄位包含 `command: kiro-cli`、`args: ["acp"]`、`profile: kiro`，並註明前置需求為本機已安裝 `kiro-cli` 且執行過 `kiro-cli login`，格式比照既有的 `cursor` 範例段落，對應 spec 需求「Documentation states Kiro worker prerequisites and limits」；驗證：人工檢查 `config.example.yaml`，確認範例段落存在且欄位齊全。
- [x] 3.2 在 `README.md` 補充 Kiro worker 的啟用方式、前置需求（安裝 `kiro-cli`、執行 `kiro-cli login`）與本次仍不支援 `brain.agent` 換成 Kiro 的限制；驗證：人工檢查 README 對應段落內容正確。

## 4. 端到端驗證

- [x] 4.1 用本機已安裝且已登入的 `kiro-cli`，透過設定 `profile: kiro` 的 agent 區塊，實際跑一次 `AcpBackend.open_session` → `prompt` → `close_session` 全流程，確認 prompt 能正常收到回覆、過程不 hang、session 能正常關閉，對應 spec 需求「Worker session with Kiro supports prompt and permission asks」，並驗證 design 決策「不修改 `acp.py`」在真實 backend 組裝下依然成立（沒有出現需要新增 `_EXTENSION_OUTCOMES` 條目的 blocking extension）；驗證：手動 smoke test 觀察到上述行為，並在 commit message 記錄驗證結果。
