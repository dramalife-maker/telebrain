## Why

Go 改寫完成待辦、MCP 與事件（`go-todos-mcp-events`）後，telebrain 的核心用途「在 Telegram 跟大腦對話」仍未搬移，契約測試 `Test_Telegram_RoundTrip_AllowedUser`、`Test_Telegram_Allowlist_IgnoresDisallowedSenders` 在 Go 版失敗。這一塊牽涉 Telegram 收訊與允許名單、ACP agent session、大腦提示組裝與回覆轉送，是之後排程、心跳、收件匣主動建議都會依賴的對話基礎。

## What Changes

- `services/telegram`：在骨架的最小連線上加入訊息分派，依 `chat_allowed`（chat、使用者、選填話題）過濾；名單外的訊息不送大腦、不回覆。
- `services/agent`：ACP（stdio JSON-RPC）客戶端與 profile 機制，先支援 `claude-code` profile（自訂 command 與 args），開 session 時帶入本機 MCP server；session 存入 `sessions` 資料表供恢復。
- `services/brain`：主聊天的對話協調，依 Rust 版組裝 briefing 與訊息前綴（chat 標籤、chat_id、thread），把使用者訊息交給 agent，回合結束時送出 relay 中的回覆；長回合的佔位訊息與編輯行為比照 Rust 版。
- MCP：新增 `send_message`（與 Rust 版相同參數與 relay 行為），由 `services/mcp` 呼叫大腦的 relay。

## Non-Goals

- 其他 agent profile（codex、cursor、agy、kiro）、`/task` 派工 topic、建議討論、按鈕 callback、檔案收送、心跳與排程。
- 權限閘的完整移植（本次只需讓預設設定下的對話往返與 Rust 版一致）。

## Capabilities

### New Capabilities

- `go-telegram-brain`：Go 版 Telegram 收訊與允許名單、ACP agent session、大腦對話往返需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-telegram-brain（新）
- Affected code（go-rewrite 分支）:
  - New: services/telegram 的分派與允許名單、services/agent/、services/brain/、services/mcp 的 send_message 工具、application/session/、對應測試
  - Modified: cmd/server/wire.go、cmd/server/app.go
  - Removed: none
- 相依：`go-todos-mcp-events`（MCP server）完成後才可開始。
