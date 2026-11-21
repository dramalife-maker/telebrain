## Why

`contract-tests-batch3`（main 70e7b39）在 Rust 版全綠，但 Go 版有 8 個測試失敗：`/agent` 回「Go 版尚未支援 /agent。」，新增與修改記憶時不會通知進行中的主聊天 session。另外 TTL 到期摘要無法用黑箱測試涵蓋（`session_reset_after_hours` 最小 1 小時），Go 版也還沒實作。這三項都是主聊天每天會碰到的 session 行為。

## What Changes

- `/agent <名稱>`：管理員限定，切換目前聊天或 topic 的 session 到指定且已啟用的 agent，保留專案綁定；名稱錯誤或缺少時回 Rust 版相同文字且不改 session；切換前對任何 live session 做摘要，新 session 收到摘要。行為與文字比照 Rust 版 `src/commands.rs`、`src/brain.rs`。
- 記憶通知：`memory_add`、`memory_update`（MCP 與 `/remember`）成功後，靜默通知 live 主聊天 session；全域記憶通知所有主聊天，限定範圍的記憶只通知相符的 session；topic 不通知；設定主場 thread 時只通知主場。
- TTL 到期摘要：主聊天 slot 開啟超過 `session_reset_after_hours` 後，下一則訊息觸發替換前先摘要，關閉後照常以記錄的 session id resume、resume 失敗才開新 session 並注入摘要；非主聊天不摘要；以單元測試涵蓋。

## Non-Goals

- 其他斜線指令（`/task`、`/project`、`/system`、`/close`、`/whoami`）。
- codex 的權限收緊（待使用者決定）。

## Capabilities

### New Capabilities

- `go-agent-switch-notify`：Go 版 `/agent` 切換、記憶通知與 TTL 到期摘要需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-agent-switch-notify（新）
- Affected code（go-rewrite 分支）:
  - New: `/agent` 指令處理與測試、記憶通知與測試、TTL 摘要測試
  - Modified: services/brain/、services/conversation/、application/memory/、services/mcp/、cmd/server/wire.go（如需）
  - Removed: none
