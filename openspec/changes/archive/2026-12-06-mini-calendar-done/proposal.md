## Why

擁有者 2026-12-06 發現手機 Mini App 行事曆顯示已完成待辦的方式與桌面版不同：
- 手機把已完成的留在到期日加刪除線。
- 沒有到期日的已完成待辦看不到。
- 已取消的可能還在。

擁有者決定手機照桌面版邏輯。

## What Changes

- 手機行事曆：
  - 未完成待辦照到期日放。
  - 已完成待辦改放在完成日期、前面打 ✓、排在完成時間；資料來自 `/mini/api/todos/completed`，範圍與格子相同。
  - 已完成與已取消的待辦不在到期日顯示；已取消的一律不顯示。
  - 有已完成待辦的日子也標點。
- 只改手機前端。

## Non-Goals

- 桌面版、後端。
- 待辦類型篩選（桌面有，手機沒有）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `mini-app-ui`：「Mini App calendar tab」加入已完成與已取消待辦的放置規則。

## Impact

- Affected specs: mini-app-ui
- Affected code: views/mini/calendar.js, views/mini/mini.css（若需要）, scripts/test-mini.cjs, CHANGELOG.md
