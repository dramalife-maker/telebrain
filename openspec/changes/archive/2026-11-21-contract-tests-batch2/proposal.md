## Why

Go 改寫已讓第一批 16 個契約測試全綠（`go-telegram-brain`），但 Rust 版每天會用到的斜線指令、長期記憶與重置摘要都沒有契約測試保護；Go 版搬這些功能時無法確認行為一致。依 `docs/design/architecture.md` 第 8 節與改寫計畫，搬移前先在 main 補上這些情境，並在 Rust 版跑綠。

## What Changes

- 在 `contract-tests/` 新增第二批情境，涵蓋：
  - 斜線指令只有管理員能觸發（`chat-allowlist`）。
  - `/reset` 重新載入大腦 session、`/help` 列出重置指令（`brain-session-reload`）。
  - `/remember` 管理長期記憶，MCP `memory_add`／`memory_list`／`memory_update`／`memory_remove`，記憶大小限制與 chat／thread 範圍，新的主聊天 session 在 briefing 後收到記憶清單（`explicit-long-term-memory`）。
  - 主聊天 session 在重置前產生摘要、新 session 在 briefing 後收到上次摘要、摘要失敗不阻擋重置（`session-reset-summary`）。
- 視需要擴充假 agent 的腳本能力（例如回應摘要請求、記錄每個 session 收到的 briefing 與記憶注入），並更新 README。
- 第一批既有測試維持全綠。

## Non-Goals

- Go 版的實作（之後依這批測試另開 Go change）。
- 排程、收件匣、外部同步、附件、建議討論、其他 agent profile 的情境（後續批次）。
- 修改 Rust 版行為；若測試揭露 Rust 版與規格不符，回報 pm1，不在本次修 Rust。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：情境覆蓋要求新增第二批（斜線指令、長期記憶、重置摘要）。

## Impact

- Affected specs: contract-tests
- Affected code（main）:
  - Modified: contract-tests/harness/、contract-tests/internal/（假 agent 腳本能力）、contract-tests/README.md
  - New: contract-tests/ 下的第二批測試檔
  - Removed: none
- Rust 程式不修改。

