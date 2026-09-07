## Why

Inbox digest 排程已會在設定時刻觸發，但 `run_forever` 的 digest body 仍是 stub（只打「管線 body 由後續接線填實」log 並寫 `last_digest_end`），既有 `candidates`／`names`／`summary`／`confirm` 模組與 `inbox-digest` 規格要求的分析、summary、主場確認清單都沒有真正執行。運算子因此感覺 digest「沒作用」。

## What Changes

- 把到期後的 digest body 接到完整管線：讀視窗 JSONL → 缺名補齊 → 候選分析 → 寫 per-thread summary → bot 主場送確認清單（含 inline 進 todo／略過）
- 接上確認 callback：add → 本地 `mytodo_add` + `captured`；dismiss → `dismissed`；冪等、不走 Notion
- 分析失敗時不標記 status、不寫 mytodo，並通知 bot 主場
- 補齊 `inbox_summary_get` MCP（規格已要求、目前僅有 schedule get／set）
- 模型判定走獨立 completion／agent 路徑，**不**注入日常 brain session transcript

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-digest`: 明確要求排程觸發後必須執行完整 digest 本體（分析／summary／確認／失敗通知），禁止 stub-only 完成；補齊 summary MCP 讀取與主場 callback 行為邊界

## Impact

- Affected specs: `inbox-digest`
- Affected code:
  - Modified: `src/inbox/runtime.rs`, `src/inbox/digest.rs`, `src/inbox/store.rs`, `src/main.rs`, `src/chat/telegram.rs`, `src/mcp/tools.rs`
  - New: `src/inbox/pipeline.rs`（若把 orchestrator 從 runtime stub 抽出）, `src/inbox/classifier.rs`（RequestClassifier 實作）
  - Removed: (none)
