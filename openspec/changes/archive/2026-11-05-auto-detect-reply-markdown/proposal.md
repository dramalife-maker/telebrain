## Why

Agent 遺漏 format 或直接輸出文字時，Markdown 標記會以純文字出現在 Telegram。使用者已確認只對未指定格式與串流回覆啟用自動偵測，保留明確 plain 的原文。

## What Changes

- 未指定 send_message format 時，以 Markdown parser 判斷內容，選擇 richMessage 或 plain。
- Brain 的串流回覆 fallback 使用相同偵測器。
- 明確 plain、html、richMessage 與 markdown 別名的行為維持原樣。
- 加入格式選擇紀錄及回歸測試。

## Capabilities

### New Capabilities

無。

### Modified Capabilities

- `agent-reply-channel`: 未指定格式依 Markdown 結構決定；既有串流 fallback 依相同規則選擇格式。

## Impact

涉及 Cargo.toml、Cargo.lock、src/chat/mod.rs、src/chat/format.rs、src/mcp/tools.rs、src/brain.rs、README.md。新增 pulldown-cmark；不修改 SQLite 或執行中的服務。
