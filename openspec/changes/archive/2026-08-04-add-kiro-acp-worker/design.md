## Context

Telebrain 的 ACP backend（`src/telebrain/agents/acp.py`）已經用 `AgentProfile`（`agents/profiles.py`）把不同 ACP agent 的協定差異（auth、mode id 對應、resume RPC）抽成資料，`_AcpClient.ext_method` / `ext_notification` 已有通用的 blocking-extension 自動拒絕與 notification no-op 機制（`add-cursor-acp-worker` 引入）。本次要新增 Kiro CLI（`kiro-cli acp`）作為第二個 worker-only profile。

實作前已用本機已安裝且已登入的 `kiro-cli`（`kiro-cli-chat 2.16.0`）直接跑過真實 ACP 交握（腳本送 JSON-RPC，非透過 telebrain），得到以下確定事實：
- `initialize` 回應：`authMethods: []`、`agentCapabilities.loadSession: true`。
- `session/new` 與 `session/load` 回應都帶 `modes.availableModes`，固定包含 `kiro_default`（`currentModeId` 預設值）與 `kiro_planner`（"Specialized planning agent that helps break down ideas into implementation plans"）。
- 完整跑一輪 `session/prompt`（無 tool call，純文字回覆）到 `stopReason: "end_turn"`，過程中 agent 送出的所有 vendor extension（`_kiro.dev/mcp/server_initialized`、`_kiro.dev/commands/available`、`_kiro.dev/subagent/list_update`、`_kiro.dev/metadata`）皆為 notification（無 `id` 欄位），沒有出現任何 blocking request（`method` + `id` 同時存在）。

## Goals / Non-Goals

**Goals:**

- 新增 `KIRO` `AgentProfile`，讓 `agents.kiro` 設定區塊可以用 `profile: kiro` 啟用 Kiro CLI 當 worker。
- `config.py`、`config.example.yaml`、README 比照現有 Cursor 段落更新。

**Non-Goals:**

- 不支援 `brain.agent` 換成 Kiro（跟 Cursor 一樣，本階段只做 worker，brain 仍固定用 Claude Code；缺 MCP 整合驗證與長駐 session 的可靠性驗證）。
- 不新增 Kiro 專屬的 blocking-extension 處理：實測顯示 Kiro 在一般 prompt turn 中不會送出 blocking `ext_method` request，既有的通用 fallback（`_EXTENSION_OUTCOMES.get(name, "cancelled")`）已足夠；若未來實測發現有 blocking 案例，屬於另一個變更的範圍。
- 不處理 `authMethods` 非空、或本機未執行過 `kiro-cli login` 時的行為——這種狀況下 Kiro profile 會落入 `auth_method_id=None` 路徑，直接嘗試 `session/new` 並讓 Kiro CLI 自身回錯，錯誤訊息呈現方式不在本次範圍內調整。

## Decisions

### Kiro profile：不呼叫 authenticate（比照 Claude Code，而非 Cursor）

`initialize` 在已登入狀態下回傳 `authMethods: []`；Kiro 的認證是透過 `kiro-cli login` 走 out-of-band 流程，不是靠 ACP `authenticate` RPC。因此 `KIRO.auth_method_id = None`，跟 `CLAUDE_CODE` 一樣「initialize 後不呼叫 authenticate」，而不是像 `CURSOR` 那樣需要先呼叫 `authenticate(method_id="cursor_login")`。

替代方案：比照 Cursor 設 `auth_method_id="kiro-login"`（GitHub issue kirodotdev/Kiro#6603 提到過這個 method id 存在於某些情境）。但本機實測在已登入狀態下 `authMethods` 是空陣列，代表沒有 method 可呼叫；若日後遇到未登入情境需要不同行為，屬於獨立的後續變更（見 Non-Goals）。

### mode_ids 對應：`ASK -> "kiro_default"`、`PLAN -> "kiro_planner"`

實測 `session/new` 與 `session/load` 回應中的 `modes.availableModes` 固定包含這兩個 id，語意分別對應「預設 agent」與「規劃導向 agent」，與 telebrain 既有的 ASK / PLAN 語意一致。

替代方案：`kiro_guide`（文件問答用途）與本機使用者自訂的 agent（例如探測時看到的 `dev-dba`，來自本機 `~/.kiro/` 或專案 `.kiro/` 的個人化設定）都不適合當 telebrain 的固定 mode 對應，因為它們不是 Kiro CLI 的標準內建 mode，換一台機器可能不存在。

### resume_kind：`"load_session"`

`agentCapabilities.loadSession: true` 且實測 `session/load` 可正常回應（含 modes / models），對應 `AcpConnection.load_session`，與 Cursor 相同，不是 Claude Code 的 `resume_session`。

### 不修改 `acp.py`

`ext_method` 目前的 fallback（`_EXTENSION_OUTCOMES.get(name, "cancelled")`）與 `ext_notification` 的 no-op，行為上已經涵蓋「未知 vendor extension 一律安全處理」。實測一輪完整 prompt turn 沒有出現任何 blocking request，因此不需要像 Cursor 一樣在 `_EXTENSION_OUTCOMES` 加條目，也不需要新增 Kiro 專屬分支。

## Implementation Contract

**Behavior**：operator 在 `config.yaml` 的 `agents` 底下新增一個 `kiro` 區塊（`command`、`args: ["acp"]`、`profile: kiro`、`enabled: true`）後，telebrain 啟動時會把它納入可派工的 backend 清單，大腦分派時可以選擇它；未啟用或未設定時，`kiro` 不出現在可派工清單中。

**Interface / data shape**：
- `src/telebrain/agents/profiles.py`：新增模組層級常數 `KIRO = AgentProfile(name="kiro", auth_method_id=None, mode_ids={SessionMode.ASK: "kiro_default", SessionMode.PLAN: "kiro_planner"}, resume_kind="load_session")`，並加入 `PROFILES` dict。
- `src/telebrain/config.py`：`AgentConfig.profile` 的 `Literal["claude-code", "cursor"]` 擴充為 `Literal["claude-code", "cursor", "kiro"]`。

**Failure modes**：
- 設定檔引用未知 profile 名稱（例如打錯字）沿用既有行為：`get_profile` 對未知名稱丟 `ValueError`，訊息列出可用 profile 名稱，啟動時失敗（此行為由 `acp-agent-profiles` 既有 spec 涵蓋，本次不新增邏輯，只是 `kiro` 會出現在可用清單裡）。
- Kiro CLI 未安裝或未登入時的行為，沿用 `AcpBackend` 現有的行程啟動 / RPC 失敗處理，不在本次新增特化邏輯。

**Acceptance criteria**：
- `tests/test_profiles.py` 新增案例驗證 `PROFILES["kiro"]` 的 `auth_method_id`、`mode_ids`、`resume_kind` 三個欄位值。
- `tests/test_config.py` 新增案例驗證 `profile: kiro` 能通過 `AgentConfig` 驗證。
- `tests/test_main.py` 新增案例驗證 `agents.kiro` 設定（`enabled: true`）會被 `_build_backends`（或對應建構函式）納入 backend 清單，且會用 `KIRO` profile 建構。
- `tests/test_acp.py`：確認既有的 `ext_method` fallback／`ext_notification` no-op 測試涵蓋未知 extension 名稱的通用案例，不需要新增 Kiro 專屬 mock（因為沒有 Kiro 專屬分支要測）。

**Scope boundaries**：
- In scope：`profiles.py` 新增 `KIRO` profile、`config.py` Literal 擴充、`config.example.yaml` 與 README 文件更新、對應測試。
- Out of scope：`acp.py` 邏輯變更、`brain.agent` 支援 Kiro、未登入/認證失敗情境的錯誤訊息優化、Kiro 專屬 blocking extension 處理（目前無實測依據需要）。

## Risks / Trade-offs

- [Risk] Mode id（`kiro_default`/`kiro_planner`）或 loadSession 行為未來版本的 Kiro CLI 可能改變 → Mitigation：跟現有 Claude/Cursor profile 一樣屬於硬編碼假設，若 Kiro CLI 升級後改變，會在啟動或第一次 prompt 時因 unknown mode id 由 Kiro CLI 端報錯，可觀察性足夠及早發現；不在本次做動態探測 mode 清單的機制。
- [Risk] 本次實測只涵蓋「已登入、無 tool call」的最小情境，未測試 tool call（`fs/read_text_file` 等）或未登入情境下的行為 → Mitigation：`read_text_file`/`write_text_file` 沿用既有的 `NotImplementedError` stub（client 本來就不宣告 fs 能力），跟 Claude Code / Cursor 一致，風險不因新增 Kiro 而升高。

