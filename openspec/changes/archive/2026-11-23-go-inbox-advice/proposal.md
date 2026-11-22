## Why

`contract-tests-batch9` 的主動建議測試在 Go 版全部失敗，待辦目的地的兩個測試也等著 advice 通知。這是 `docs/design/go-inbox-db.md` 拆分的第 4 份。主動建議重複出現的問題 Rust 修了三輪（`.claude/docs/problems/advice-duplicates.md`），Go 版必須保留這些修正。

`go-inbox-todo-destination` 驗收時，自動安全審查判定 HIGH：處理不可信收件匣內容的 agent 回合若解析到 codex（Go 版一律 bypass、不經權限閘門），對方在群組訊息中的 prompt injection 可能讓 codex 執行任意指令。這是 Go 新增的暴露面，必須在主動建議上線前擋住。

## What Changes

- 處理不可信收件匣內容的 agent 回合（分類器、`mcp_agent` 目的地、advice 分析、重新評估、討論）只在尊重權限閘門的後端執行；解析到 codex 時拒絕並回明確錯誤。codex 在其他用途的權限設定不變。`destinationGate` 改為精確比對伺服器名稱。
- M-B migration：重建 `inbox_advice_batches`、`inbox_advice_inputs`、`inbox_advice_messages`。前置轉換、子表暫存、執行順序照 `docs/design/go-inbox-db.md` 第 6.2–6.4 節。
- 主動建議主流程：
  - 明確開啟後才啟用，設定持久化相容；
  - 分析擷取文字時有範圍上限；隔離分析，產出結構化建議；
  - 批次所有權與獨立狀態；重試有上限，會到期；
  - 依序送到操作者主場；來源標籤可讀且持久；
  - 語言與證據邊界；未結案建議清單視為不可信參考；
  - 背景 tick 接上共用關閉流程。
  - 行為與文字比照 Rust 版 `src/inbox/advice.rs`、`advice_store.rs`、`advice_agent.rs`。
- 第 6.1 節的條件式狀態寫入：
  - skip／success 加 `status='pending_analysis'` 守衛；
  - 失敗改單一 UPDATE；
  - 一次 UPDATE 完成過期處理；
  - dismiss／restore 守衛；
  - 送達成功的狀態條件；
  - `create_batch` 改 `ON CONFLICT DO NOTHING`；
  - `accept_advice` 補寫 `todo_ref`。
- 主題分組重新評估與去重：
  - 送出後收到操作者回覆時重新評估；只有對方訊息時不結案；
  - 結案後離開操作者介面；對方追問時通知；
  - 主題群組持有後續 inbound。
  - 規則照 `advice-duplicates.md` 三輪的最終結果。
- Telegram 加入待辦按鈕，接 `go-inbox-todo-destination` 的 sink；按鈕回呼要授權。
- 測試用 tick 觸發路由（`TELEBRAIN_TEST_TICK_TRIGGERS`）的 advice 部分，路徑與回應照 `contract-tests/README.md`。
- digest 排除 advice 持有的來源。
- `GET /api/inbox` 回傳 advice。

## Non-Goals

- 建議討論、MCP 草稿提案與大腦略過（`go-inbox-advice-thread`）。
- 需要真實 MTProto 的 topic 名稱查詢。

## Capabilities

### New Capabilities

- `go-inbox-advice`：Go 版主動建議需與 Rust 版一致，並採用 DBA 審查的狀態寫入規則。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-inbox-advice（新）
- Affected code（go-rewrite 分支）:
  - New: M-B migration、domain／application／repository 的 advice、services/inbox 的 advice 分析與送達、測試
  - Modified: application/inbox（digest 排除、列表加 advice）、services/telegram（advice 按鈕）、routers（tick 觸發路由）、cmd/server/wire.go
  - Removed: none
