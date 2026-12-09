## Why

擁有者 2026-12-09 決定：followup 完成或取消後直接從資料表刪除，不做定時清理。現況（database/repository/followup.go）完成與取消都只改成 `done`、永不刪除，清單會一直變長。

## What Changes

- `followup_cancel`：直接刪除該筆 active followup（取消沒有結果要交付）。
- `followup_complete`：先存結果並排進對話回覆（照舊），等結果以不顯示的提示交給該對話的主對話 session 之後，才刪除該筆；交付失敗就保留，等該 session 下一次可用時重試，成功才刪。
- 「完成」與「取消」不再需要區分。
- 次數用完而放棄（abandoned）時也直接刪除。
- 既有殘留：一次性清理 migration 刪掉已放棄的、已完成且結果已交付的、舊的取消；結果還沒交付的保留，交付後自然刪除。正式環境執行前先請擁有者確認要刪的 id。

## Non-Goals

- 定時清理。
- 改變 followup 執行、重試、放棄的規則。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `async-mcp-followup`：修改「Brain can create cancel and list followups via MCP」（取消即刪除）與「Completing a followup notifies the resident brain with the final result only」（交付後刪除、失敗保留）。

## Impact

- Affected specs: async-mcp-followup
- Affected code:
  - 取消：database/repository/followup.go:123（`Cancel`）、application/followup/command/followup.go:128
  - 完成與交付：database/repository/followup.go:128（`Complete`）、:137（`PendingNotices`）、:142（`MarkNotified` → 改為交付後刪除）；services/brain/followup.go:46-68（`drainFollowups`，交付成功才呼叫）
  - 一次性清理：新 migration
- 測試：repository、application、services/brain 測試，contract-tests