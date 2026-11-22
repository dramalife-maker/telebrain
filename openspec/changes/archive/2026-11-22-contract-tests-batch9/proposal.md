## Why

第八批鎖住了收件匣的擷取、digest 與 API。收件匣剩下的主動建議、建議討論與待辦目的地，是最複雜、也最常出問題的部分（重複建議修了三輪，見 `.claude/docs/problems/advice-duplicates.md`）。Go 版搬移這部分前，需要黑箱測試鎖住行為。

## What Changes

- 第九批契約測試，對應以下 Requirement：
  - `inbox-proactive-advice`：全部，但需要真實 MTProto 的「Bounded topic lookup through the existing user connection」除外。
  - `inbox-advice-thread`：全部。
  - `inbox-todo-destination`：全部（`mcp_agent` sink 以假外部 MCP 伺服器與假 agent 驗證）。
- 重複建議三輪修正的情境（`advice-dedupe-open-matters`、`inbox-advice-candidate-dedupe`、`advice-topic-group-reeval`）中，已寫進上述 spec 的部分一併涵蓋。
- 擴充 harness：
  - 主動建議分析、重新評估、討論回合的假 agent 腳本；
  - 讀取建議批次與討論訊息的輔助；
  - 假外部 MCP 伺服器用於 `mcp_agent` 目的地。

## Non-Goals

- 需要真實 MTProto 的 topic 名稱查詢。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第九批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第九批測試檔
  - Modified: contract-tests/ 的 harness、假 agent、README.md
  - Removed: none
