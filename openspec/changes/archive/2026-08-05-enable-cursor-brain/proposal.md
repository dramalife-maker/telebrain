## Why

Cursor CLI 已可當 worker，但 `brain.agent` 仍被文件標成不支援——先前缺的是 MCP 注入與權限閘道的實機驗證。本機 spike 已確認 Cursor 能開 brain session、看見並呼叫 telebrain HTTP MCP；差的是 Cursor 回報的 MCP 工具 title 格式與 Claude Code 不同，現有白名單對不上會一律拒絕。

## What Changes

- 允許 `brain.agent` 指向 `profile: cursor` 的 catalog entry，常駐大腦 session 走既有 Cursor profile（auth / mode / resume）
- Brain 權限閘道同時接受 Claude Code 式 `mcp__<server>__<tool>` 與 Cursor 式 `<server>-<tool>: <tool>`（或等價變體）title，使 telebrain（與可選 notion）MCP 工具可被放行
- 更新 `README.md` / `config.example.yaml`：文件化如何把大腦切到 Cursor，移除「本階段不支援 brain=cursor」限制
- 保留 blocking extension（`cursor/ask_question`、`cursor/create_plan`）自動拒絕／跳過的既有行為

## Capabilities

### New Capabilities

- `cursor-acp-brain`：Cursor 可作為常駐大腦——MCP 注入、權限 title 對齊、設定與文件支援

### Modified Capabilities

- `cursor-acp-worker`：文件需求改為允許 `brain.agent` 使用 Cursor；worker 行為本身不變

## Impact

- Affected specs: `cursor-acp-brain`（新增）、`cursor-acp-worker`（修改）
- Affected code:
  - Modified:
    - src/telebrain/brain.py
    - README.md
    - config.example.yaml
    - tests/test_brain.py
  - New: (none)
  - Removed: (none)
