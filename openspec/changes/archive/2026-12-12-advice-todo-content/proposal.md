## Why

擁有者 2026-12-11 發現從建議按「加入待辦」建立的待辦，標題是「[inbox] 聊天名稱 (id)」、內文只有原始訊息，看不出要做什麼。擁有者確認新格式：標題用建議的 AI 標題，內文依序放摘要、下一步、待釐清，最後放原始訊息（不放已知事實）。

## What Changes

- 從建議加入待辦（控制台、Mini App、Telegram 通知按鈕 `advice:add:<id>`，共用 `POST /api/inbox/advice/{id}/accept` 流程）時：
  - 標題＝建議的 AI 標題。
  - 內文＝「摘要」「下一步」「待釐清」（各為一段，空的省略）＋ `---` ＋「原始訊息」＋ 現行 `[inbox]` 多行格式（含 `id:` 行）。
- 建議沒有 AI 結果（失敗、無標題）時退回現行格式。
- 摘要報告確認（candidate accept、Telegram 確認按鈕）不變。

## Non-Goals

- 已連待辦的建議再按加入（沿用最新待辦）、從摘要報告先加過的訊息（沿用那張待辦）的行為。
- `mytodo_add` 帶 `advice_id` 的路徑。
- 改已存在的待辦。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：新增「Todo added from an advice carries the advice's summary」。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code: application/inbox/command/advice.go（AcceptAdvice）、application/inbox/command/actions.go（AddCandidate 需能帶入自訂標題與內文）、domain/inbox/confirm.go（新內文組合函式）、todo sink（標題來源）
- 測試：application/inbox、domain/inbox、contract-tests（advice accept）