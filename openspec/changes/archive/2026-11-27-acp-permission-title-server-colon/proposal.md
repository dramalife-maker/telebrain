## Why

擁有者回報：2026-11-26 的 agent 排程全部失敗，例如排程 #1「每日晨報」回報 `send_message` 和 `mytodo_list` 權限被拒。正式 log 從 06:01 起出現 `a schedule asked for an unknown tool, refused`，title 是 `telebrain: send_message`、`telebrain: mytodo_list`。11-25 以前沒有這種紀錄。

2026-11-25 擁有者把 `@agentclientprotocol/claude-agent-acp` 從 0.64.1 升到 0.112.0，新版權限請求的 title 格式改成 `<server>: <tool>`。`services/mcp/server.go` 的 `PermissionTitles` 只認得 `mcp__telebrain__<tool>`、`telebrain-<tool>`、`@telebrain/<tool>`、`<tool>` 等舊格式，所以排程閘門把它當成不認識的 MCP 工具拒絕。同一份清單也用在 followup 與短命 agent 的閘門，以及大腦討論回合的 `allowsTitle`，這些路徑都受影響。

## What Changes

- `PermissionTitles` 加入 `telebrain: <tool>` 格式，讓排程、followup、短命 agent、建議討論的閘門都認得新版 claude-agent-acp 的 title。
- 其他 server 的 `<server>: <tool>` 仍視為不認識的工具，照舊拒絕。

## Impact

- 影響規格：`go-schedules`。
- 影響程式：`services/mcp/server.go`，以及引用它的閘門測試；必要時調整 `contract-tests/` 的假 agent，讓它也能送新格式的 title。
