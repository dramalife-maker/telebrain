## Why

個人 Telegram Inbox 已能擷取訊息與產生待辦候選，使用者目前沒有漏接問題；缺少的是根據已擷取對話，主動提出待釐清細節、下一步建議與回覆草稿，並能接著在主對話討論。以現有 Inbox 作為第一個軟體感知來源，保持模組責任清楚，避免新增通用事件框架。

## What Changes

- 新增預設關閉的 Inbox 主動建議開關；開啟後以固定、批次的背景檢查分析新文字訊息。
- 新增 Inbox Advice 流程：以有限的同聊天／話題上下文，找出值得討論的請求或決策，保存來源、已知事實、缺少條件、下一步與可選回覆草稿。
- 保存獨立於 Digest 的分析進度與建議狀態；無建議也記錄已分析，忙碌時留待處理，失敗採有限重試。
- 將建議送至既有 operator home 對話；使用者回覆建議訊息時，Brain 可從持久資料恢復對應上下文並延續討論。
- 既有 Digest、待辦確認、Heartbeat 與 Followup 保持各自用途；主動建議不更改 captured／dismissed 狀態，不代替使用者對外回覆。

## Capabilities

### New Capabilities

- `inbox-proactive-advice`: Inbox 批次建議、持久狀態、主對話送達及回覆接續，以及最小啟用設定。

### Modified Capabilities

(none)

## Impact

- Affected specs: 新增 inbox-proactive-advice；沿用 inbox-capture、inbox-digest、configurable-home-thread、agent-reply-channel 的既有契約。
- Affected code:
  - New: `src/inbox/advice.rs`、`src/inbox/advice_store.rs`、`src/inbox/advice_agent.rs`。
  - Modified: `src/inbox/mod.rs`、`src/inbox/runtime.rs`、`src/brain.rs`、`src/main.rs`、`src/db/schema.sql`、`src/db/store.rs`、`src/db/settings.rs`、`src/config.rs`、`src/settings/handlers.rs`、`src/settings/page.html`、`src/settings/tests.rs`、`README.md`。
- 沿用 SQLite、ACP 與 ChatAdapter；不新增服務、依賴套件、Webhook API 或 MCP 工具。
