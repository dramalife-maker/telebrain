## Why

桌面 Agent／大腦的模型欄是手打的。各家 CLI 的可用 id 不同，一般使用者不知道填什麼。清單該由 profile 提供，並快取在 sqlite，讓重開桌面立刻有下拉；Claude Code 沒有非互動 list，要用 seeder 先寫入常見 id。

## What Changes

- 每個 agent profile 實作 `list_models`（有 CLI 就 spawn 解析；沒有就只靠 seeder）
- sqlite 新增 `agent_models` 快取表；開庫時跑 seeder（至少 claude-code）
- 有 CLI 清單的 profile（kiro、cursor，以及可解析的 codex）成功抓到後覆寫該 profile 的 `cli` 列
- 桌面模型欄改為下拉（仍可手打空值＝用 CLI 預設）
- loopback `GET /api/models?profile=` 讀快取，可選強制刷新

## Capabilities

### New Capabilities

- `profile-model-catalog`: profile 模型清單、sqlite 快取、seeder、桌面下拉與 REST

### Modified Capabilities

- `acp-agent-profiles`: profile 擁有 `list_models`
- `settings-web-ui`: Agent／大腦模型欄從快取清單選，不是純文字框

## Impact

- Affected specs: `profile-model-catalog`, `acp-agent-profiles`, `settings-web-ui`
- Affected code:
  - New: （seeder 可放 `src/agents` 或 `src/db`，不另開 crate）
  - Modified: `src/db/schema.sql`, `src/db/store.rs`, `src/agents/profile.rs`, `src/agents/profiles/claude_code.rs`, `src/agents/profiles/cursor.rs`, `src/agents/profiles/kiro.rs`, `src/agents/profiles/codex.rs`, `src/settings/handlers.rs`, `src/settings/page.html`, `src/settings/tests.rs`
  - Removed: （無）
