## Why

擁有者 2026-12-07 回報（建議 #184）：待釐清問題已經標成「已回答」，卻仍顯示「代問」按鈕。已經有答案的問題不需要再問。

## What Changes

- 桌面版與手機 Mini App：已回答的待釐清問題不顯示「代問」，未回答的照常顯示。
- 自動詢問：建議的待釐清問題全部都已回答時，不自動詢問。這條直接寫進尚未封存的 `advice-auto-ask` 規格。

## Non-Goals

- 改變「已回答」的判定方式。
- 回覆草稿的「送出」（與問題是否回答無關）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `advice-send`：「Confirmation before sending」裡已回答的問題不顯示「代問」。

## Impact

- Affected specs: advice-send；openspec/changes/advice-auto-ask（文字更新）
- Affected code: views/js/inbox/send.js（或 detail.js）, views/mini/send.js, views/mini/inbox.js, services/inbox 自動詢問條件, scripts/test-views.cjs, scripts/test-mini.cjs, CHANGELOG.md
