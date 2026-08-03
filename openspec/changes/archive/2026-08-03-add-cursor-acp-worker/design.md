## Context

telebrain 透過 `AcpBackend` 用 ACP stdio 驅動 agent CLI。設定上 `agents` 已是多 agent 字典，`_build_backends` 對每個 enabled agent 建同一個 backend；brain 與 worker 共用這條路，差別在是否注入 MCP、cwd、mode。

實務上只驗證過 `claude-agent-acp`。Cursor CLI 的官方 ACP 入口是 `agent acp`，協定上有額外假設：`authenticate`（`cursor_login`）、mode id 為 `agent` / `plan` / `ask`、resume 走 `session/load`、以及 blocking extension methods。現有 `_MODE_IDS` 與「initialize 後直接 new_session」會讓 Cursor worker 不穩或直接掛住。

## Goals / Non-Goals

**Goals:**

- 讓 Cursor CLI 可設定為 enabled **worker**，經既有 dispatch / executor 路徑跑任務
- 用 **agent profile** 集中協定差異，Claude Code 行為回歸不變
- Blocking Cursor extension 必須有即時拒絕／略過回應，避免 worker 無聲掛死
- 文件與 example config 寫清安裝、登入、本階段限制

**Non-Goals:**

- 本 change **不**把 brain 切到 Cursor，也不保證 Cursor 能吃 telebrain 注入的 MCP
- 不做 Telegram 版 `cursor/ask_question` / `cursor/create_plan` 完整 UI
- 不新增第二套 `AgentBackend` Protocol 實作（除 profile 外仍是同一個 ACP backend）
- 不接 Gemini 或其他尚未討論的 agent
- 不改 permission 政策語意（仍禁止 always-allow）

## Decisions

### Decision: AgentConfig 增加顯式 `profile` 欄位

`AgentConfig` 新增 `profile: Literal["claude-code", "cursor"] = "claude-code"`。`_build_backends` 把 profile 傳入 `AcpBackend`。

- 不用只靠 command 字串推斷：Windows 路徑／`.cmd` 補齊後難維護，也容易誤判
- 預設 `claude-code` 讓既有 config 零改動

替代方案：從 agent 鍵名推斷 → 鍵名是給大腦看的邏輯名，不應綁死實作。

### Decision: Profile 資料放在 `src/telebrain/agents/profiles.py`

用小型 dataclass／常數表描述：

- `auth_method_id: str | None`（Cursor: `cursor_login`；Claude: `None`）
- `mode_ids: mapping SessionMode → str`（Claude: ask→`default`, plan→`plan`；Cursor: ask→`ask` 或文件中的 agent/ask 對應——worker 的 ASK 對應 Cursor 的 `agent`，PLAN 對應 `plan`）
- `resume_kind: resume_session | load_session`
- 其他僅 Cursor 需要的 client handler 註冊點

`acp.py` 在 `_start` 讀 profile，不散落 if agent == cursor。

**Cursor mode 對應（本 change 採納）：**

| telebrain SessionMode | Cursor ACP mode id |
| --------------------- | ------------------ |
| ASK                   | `agent`            |
| PLAN                  | `plan`             |

（Cursor 另有 `ask` 唯讀模式；與 telebrain 的 ASK＝「可做事但要問權限」不一致，故 worker ASK 對 `agent`。）

### Decision: `_AcpClient` 實作 Cursor blocking extension 的安全回應

在 client 上實作／掛上 Cursor extension 處理：

- `cursor/ask_question` → 立即回 `skipped` 或 `cancelled`
- `cursor/create_plan` → 立即回 `rejected` 或 `cancelled`
- 通知型（`update_todos` / `task` / `generate_image`）可 no-op

若 Python `acp` SDK 用動態 method dispatch，確保未知 method 不會拋未處理例外拖死 JSON-RPC。實作時以 SDK 實際 hook 為準；測作用 fake conn／fake request。

### Decision: Windows 上 `agent` 命令解析

沿用 `_resolve_command` 對無副檔名補 `.cmd` 的行為。文件註明：Cursor CLI 需在 PATH；若本機是 `agent.exe`，允許 config 寫完整檔名。不做特別的 `~/.local/bin` 探測。

### Decision: 本階段不 spike MCP；brain 維持 Claude

Worker 本來就不注入 telebrain MCP（僅 brain 注入）。Cursor worker 路徑不依賴 session 級 MCP。brain→Cursor 留待後續 change，並以 MCP + auth 整合 spike 為入場條件。

### Decision: 測試策略以單元為主、手動 spike 為輔

- 單元：profile mode mapping、Claude 路徑不呼叫 authenticate、Cursor 路徑會呼叫、extension 回應不掛起、未知 profile fail fast、permission 仍避開 always
- 手動（tasks 列出 checklist，非 CI）：本機已 `agent login` 時，對註冊專案跑一次短 prompt，確認有文字輸出與正常 stop_reason

## Implementation Contract

**Behavior**

- 設定 `agents.cursor`（`profile: cursor`, `command: agent`, `args: [acp]`, `enabled: true`）後，dispatch 可選 `cursor`；executor 能開 session、prompt、處理權限、關閉行程
- 未改 `profile` 的既有 `claude-code` 設定行為與今日相同（mode id、無 authenticate）
- Cursor blocking extension 被呼叫時，client 在同一個 event loop turn 內回覆，不依賴使用者 Telegram 輸入

**Interface / data shape**

- `AgentConfig.profile`: `"claude-code"` | `"cursor"`（預設 `"claude-code"`）
- `AcpBackend(command, args, profile=...)`
- `config.example.yaml` 含註解掉的 cursor 範例與 `profile: cursor`

**Failure modes**

- 未知 `profile`：config 驗證或 backend 建構期失敗，訊息含合法值
- Cursor 未登入／`agent` 不在 PATH：session 開起失敗，錯誤向上拋，run 標記 failed（與現有 agent 啟動失敗相同，不吞掉）
- extension 被 skip/reject：允許 agent 自行降級或結束；telebrain 不把它當成權限政策通過

**Acceptance criteria**

- `tests/test_acp.py`（及必要的 config 測試）覆蓋上述 profile／auth／mode／extension 行為
- `pytest` 相關測試通過
- README + `config.example.yaml` 含前置條件與 non-goal（brain 不用 Cursor）
- 手動 spike checklist 在 tasks 中可勾選

**Scope boundaries**

- In: worker Cursor、profile 機制、文件、測試
- Out: brain=Cursor、Telegram extension UI、新 Protocol 實作、其他 agent

## Risks / Trade-offs

- [Cursor mode/`session/load` 與 SDK 方法名不一致] → 實作前對照已安裝的 `agent-client-protocol`／`acp` Python SDK；必要時用薄包裝呼叫 raw RPC，並用單元測試鎖行為
- [自動 skip ask_question 降低 Cursor 能力] → 可接受；完整 UI 超出本 change。文件寫明
- [使用者把 brain.agent 設成 cursor] → 本 change 不禁止設定，但文件與 Non-Goals 明確不支援；若開 session 因缺 MCP／extension 失敗屬預期。後續可加 validator 警告
- [Windows `.cmd` 補齊對 `agent.exe` 錯誤] → 文件允許寫完整檔名；失敗時錯誤訊息應含實際 command

## Migration Plan

1. 更新程式與 example config（既有 `config.yaml` 不強制改）
2. 要用 Cursor 的人：安裝 CLI → `agent login` → 在自己的 `config.yaml` 加 cursor agent → 重啟 telebrain
3. Rollback：`enabled: false` 或刪除 cursor 條目即可回到單 agent

## Open Questions

- （實作時確認）Python ACP SDK 對 Cursor `session/load` 與 extension methods 的具體 API 名稱；若 SDK 尚未暴露，以 conn 底層 request 呼叫並在 design 實作注記
