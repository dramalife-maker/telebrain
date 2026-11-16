## Why

使用者回饋：總覽週列右上的「回到今天」在選定今天時以 `hidden` 移除，按鈕佔的空間消失，旁邊的「完整月曆 →」會位移；切換日期時版面跳動。

## What Changes

- `#overview-back-today` 在選定今天時改為保留空間但不可見、不可聚焦、不在無障礙樹中（`visibility: hidden`），選其他日時正常顯示；不再用 `hidden` 屬性切換。
- `scripts/test-control-panel.cjs` 新增測試：選今天與選其他日時，「完整月曆 →」連結的 `getBoundingClientRect().x` 相同；選今天時按鈕 computed `visibility` 為 `hidden` 且無法以 Tab 聚焦；選其他日時按鈕可見並可點擊回到今天。

## Non-Goals (optional)

- 不改按鈕文字、位置、樣式或週列其他元素。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: src/static/index.html（初始即保留空間）、src/static/js/planning/overview.js、scripts/test-control-panel.cjs
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
