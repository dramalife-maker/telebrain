## Why

Claude Code 接續舊 session 時會沿用對話紀錄裡存下的舊工具定義（2026-12-05 查證），工具改參數後，建議討論的舊 session 看不到新參數（實例 #184）。擁有者希望在控制台用 `/reset` 自行決定何時讓某則建議的討論重開 session。

## What Changes

- 控制台建議討論輸入框輸入 `/reset`（前後空白忽略、大小寫不分）時，不送到 Telegram、不交給助理，改呼叫新 API 重設該建議的討論 session。
- 新增 `POST /api/inbox/advice/{id}/session/reset`：刪除該建議在 `inbox_advice_sessions` 的紀錄，下一則討論訊息開新 session；該建議討論中（busy）時回 409、不刪除。
- 重設後在討論區顯示一則系統提示「已重開討論 session，下一則訊息會開新的對話；建議內容與已回答問題仍會帶給助理」，此提示不寫入討論紀錄。
- 討論訊息、建議內容、已回答問題、待處理提議都不受影響。

## Non-Goals

- 不改 Telegram 端的 `/reset`（主對話既有行為）與 Telegram 回覆建議的流程。
- 不做工具版本自動偵測重開。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-advice-thread`: 新增「Reset an advice discussion session from the panel」。

## Impact

- Affected specs: inbox-advice-thread
- Affected code: database/repository/inbox_advice_session.go, application/inbox/command, controllers（inbox）, routers/console.go, services/brain（忙碌判斷）, views/js/inbox/thread.js, scripts/test-views.cjs, contract-tests, CHANGELOG.md

