## Why

Telebrain 目前只能把 Claude Code 與 Cursor CLI 接成 ACP worker。Kiro CLI（`kiro-cli acp`）也是一條 ACP-compliant agent，且已透過本機 `kiro-cli acp` 實測驗證可正常完成 initialize → session/new → prompt 的完整流程，值得比照 Cursor 的做法納入可派工的 agent 清單，讓大腦在分派時多一個選項。

## What Changes

- 在 `agents/profiles.py` 新增 `KIRO` profile：`auth_method_id=None`（Kiro 在已登入狀態下 `authMethods` 回空陣列，走 `kiro-cli login` 的 out-of-band 認證，不需呼叫 `authenticate`）、`mode_ids` 對應 `{ASK: "kiro_default", PLAN: "kiro_planner"}`、`resume_kind="load_session"`（`agentCapabilities.loadSession=true`，`session/load` 已實測可用）。
- `config.py` 的 `AgentConfig.profile` Literal 加入 `"kiro"`。
- `config.example.yaml` 新增（註解掉的）Kiro worker 設定範例，比照現有 Cursor 範例段落，並註明前置需求：本機需安裝 `kiro-cli` 且已執行過 `kiro-cli login`。
- README 補充 Kiro worker 的啟用方式與前置需求。
- 不修改 `acp.py`：實測完整一輪 prompt turn，Kiro 送出的 vendor extension（`_kiro.dev/mcp/server_initialized`、`_kiro.dev/commands/available`、`_kiro.dev/subagent/list_update`、`_kiro.dev/metadata`）全部是 notification，沒有 blocking 的 `ext_method` request，既有的 `ext_notification` no-op 與 `ext_method` 預設 `cancelled` fallback 已足夠涵蓋，不需要像 Cursor 一樣新增 `_EXTENSION_OUTCOMES` 條目。

## Capabilities

### New Capabilities

- `kiro-acp-worker`: Kiro CLI 作為可派工 worker 的設定、啟用/停用、session 開啟與 resume 行為

### Modified Capabilities

- `acp-agent-profiles`: 新增 Kiro profile 的協定差異場景（不需 authenticate、mode id 對應 `kiro_default`/`kiro_planner`）

## Impact

- Affected specs: `kiro-acp-worker`（新增）、`acp-agent-profiles`（修改）
- Affected code:
  - Modified: src/telebrain/agents/profiles.py
  - Modified: src/telebrain/config.py
  - Modified: config.example.yaml
  - Modified: README.md
  - Modified: tests/test_profiles.py
  - Modified: tests/test_config.py
  - Modified: tests/test_main.py
