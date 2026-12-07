## Why

擁有者 2026-12-06：手機 Mini App 行事曆看不出待辦狀態，要點開詳情才知道。擁有者看過原型 `dist/proto/mini-calendar-status.html`，選 A（四種狀態都標）。

## What Changes

- 手機行事曆選某天後的清單，每個待辦右邊加狀態標籤：
  - 已完成（綠）
  - 逾期（紅）：未完成且到期日早於今天（台灣時間）
  - 進行中（青）
  - 未開始（灰）
- 排程照舊顯示「排程」。
- 深淺色各有一套顏色。
- 只改手機前端。

## Non-Goals

- 桌面版、後端。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `mini-app-ui`：「Mini App calendar tab」加入狀態標籤。

## Impact

- Affected specs: mini-app-ui
- Affected code: views/mini/calendar.js, views/mini/mini.css, scripts/test-mini.cjs, CHANGELOG.md
