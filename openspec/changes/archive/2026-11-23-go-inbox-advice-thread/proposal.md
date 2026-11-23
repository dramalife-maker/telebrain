## Why

`contract-tests-batch9` 的建議討論測試（`ThreadAndPropose`、`BrainDismiss`、`DiscussionReadGate`）在 Go 版失敗。這是 `docs/design/go-inbox-db.md` 拆分的第 5 份，也是收件匣的最後一份，接在 `go-inbox-advice` 之後。

## What Changes

- 建議討論：
  - 討論成員與紀錄；
  - 從主控台送出討論訊息；
  - 大腦提出草稿與回答（`inbox_advice_propose`、`inbox_advice_adopt_draft`）；
  - 建議討論 API；
  - 討論回合只能唯讀存取專案；
  - 大腦依要求略過建議（`inbox_advice_dismiss`）。
  - 行為與文字比照 Rust 版 `src/inbox/advice_thread.rs`、`src/mcp/tools.rs`、`src/settings/handlers.rs`。
- 第 7 節的規則：討論訊息以 `(chat_id, telegram_message_id)` 唯一，寫入用 `ON CONFLICT DO NOTHING`；查詢與回覆目標解析不需要 `thread_id` 條件。

## Non-Goals

- 主動建議主流程（`go-inbox-advice`）。

## Capabilities

### New Capabilities

- `go-inbox-advice-thread`：Go 版建議討論需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-inbox-advice-thread（新）
- Affected code（go-rewrite 分支）:
  - New: 建議討論的 application、controllers 與 MCP 工具、測試
  - Modified: services/brain（討論回合唯讀閘門）、services/telegram（回覆目標解析）、cmd/server/wire.go
  - Removed: none
