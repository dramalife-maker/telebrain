## Why

`contract-tests-batch8` 中 digest、收件匣 API 與排程工具的測試在 Go 版失敗：Go 沒有 digest／分類器、`inbox_*` MCP 工具與 `/api/inbox`。這是 `docs/design/go-inbox-db.md` 拆分的第 2 份，接在 `go-inbox-capture` 之後。

## What Changes

- M-A migration：重建 `inbox_candidates`，新增 `inbox_digest_state`，schema、搬資料規則與前置檢查照 `docs/design/go-inbox-db.md` 第 4.3 節。
- digest：
  - 依設定時間執行、可由 MCP 立即觸發；
  - 補齊聊天與 topic 名稱；分類器挑選未回覆的請求類候選，回覆嚴格解析；
  - 寫入分期摘要；分析失敗不破壞擷取紀錄。
  - 寫入順序照第 4.2 節：先在單一交易 upsert 候選並推進 watermark，commit 後才送 bot 主場確認清單；送出失敗不重送。這與 Rust「先送清單再寫候選」不同，是刻意的決定。
  - 確認回呼不受詢問逾時影響。
- 候選：add／dismiss／restore 依第 4.1 節以 `claimed_at` 租約認領，外部 sink 呼叫在交易外，DB 寫入錯誤不吞掉。
- 候選保留：digest 每次刪除 `captured`／`dismissed` 且早於 `summary_retention_days` 的候選。
- `last_digest_end.utc` 檔在第一次啟動時匯入 `inbox_digest_state` 一次。
- MCP 工具 `inbox_schedule_get`、`inbox_schedule_set`、`inbox_summary_get`、`inbox_digest_run`；HTTP `/api/inbox` 列表與候選動作。路徑、JSON、狀態碼與文字比照 Rust 版。
- 候選加入待辦暫時只接 mytodo 目的地；`mcp_agent` 等完整目的地屬 `go-inbox-todo-destination`。

## Non-Goals

- 主動建議、建議討論（M-B 與後續規格）。
- `mcp_agent` 待辦目的地與 token 處理。
- MTProto 補名、最近對話清單。

## Capabilities

### New Capabilities

- `go-inbox-candidates`：Go 版收件匣 digest、候選、收件匣 MCP 工具與 API 需與 Rust 版一致，並採用 DBA 審查的寫入順序與認領規則。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-inbox-candidates（新）
- Affected code（go-rewrite 分支）:
  - New: M-A migration、domain／application／repository 的候選與 digest 狀態、services/inbox 的 digest 與分類器、controllers/inbox、MCP inbox 工具與測試
  - Modified: services/scheduler 或背景任務（digest 排程）、routers/、cmd/server/wire.go
  - Removed: none
