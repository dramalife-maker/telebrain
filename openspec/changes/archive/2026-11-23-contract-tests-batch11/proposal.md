## Why

比對 Rust 與 Go 的 HTTP 路由，Go 還缺主控台會呼叫的幾條：
- `/api/calendar`
- `/api/changelog`
- `/api/models`、`/api/models/toggle`
- `/api/brain`
- `/settings/api/check-port`
- `/api/schedules/draft`
- `/api/todo-connectors/suggest`

缺這些路由，Go 版主控台的月曆、版本紀錄、模型清單、一句話建排程等畫面都會壞掉，而目前沒有契約測試保護。kiro 當大腦也還沒有測試。

## What Changes

- 第十一批契約測試，對應以下 Requirement：
  - `daily-planning`：「Calendar API」「Active agent work API」，以及 Go 尚未覆蓋的待辦 API 情境：先比對既有的待辦契約測試，只補缺的。
  - `console-changelog`：API 部分。
  - `profile-model-catalog`：模型清單與開關 API。
  - `brain-briefing-settings`：`/api/brain` 的讀取與相關設定。
  - `/settings/api/check-port`：比照 Rust 版 `src/settings/handlers.rs` 的 `check_port`。
  - `schedule-management`「Schedule draft from a sentence」：以假 agent 依腳本回應擷取結果。
  - `todo-sync-connectors`「AI-suggested connector settings」：以假外部 MCP 伺服器提供工具清單，假 agent 依腳本回應建議。
  - `kiro-acp-brain`：
    - 「Kiro catalog agent can serve as the resident brain」與「Brain permission gate accepts Kiro MCP tool titles and empty kind」，以假 agent 模擬 kiro profile；
    - 「Personal todo MCP tools use the mytodo prefix」。
- 只測 HTTP／MCP 行為，不測主控台 UI。

## Non-Goals

- 排程範本（使用者決定不做）。
- 主控台前端畫面測試。
- Windows 上 kiro CLI 指令解析（需真實 CLI）。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第十一批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第十一批測試檔
  - Modified: contract-tests/ 的 harness、假 agent、README.md
  - Removed: none
