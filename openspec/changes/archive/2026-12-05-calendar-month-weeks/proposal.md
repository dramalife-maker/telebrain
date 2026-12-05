## Why

行事曆月視圖固定排 6 週（42 格），多數月份最後一列都是下個月的日子，每天的格子因此偏小。擁有者希望像 Google 日曆一樣只排這個月實際跨的週數，讓格子變大。

## What Changes

- 月視圖的列數改為這個月實際跨的週數（從 1 號所在週的星期日到月底所在週的星期六），通常 5 列，少數 4 或 6 列。
- 格子高度依列數平均分配可用高度，列數少時每格變高。
- 資料查詢範圍跟著顯示範圍縮短（最多 42 天的既有上限不變）。

## Non-Goals

- 不改週起始日（仍為星期日）、不加週視圖。
- 不改格子內的顯示內容與側欄。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `daily-planning`: 「Month calendar」由固定六週改為依月份實際週數。

## Impact

- Affected specs: daily-planning
- Affected code: views/js/planning/calendar.js, views/css/pages.css, scripts/test-views.cjs, CHANGELOG.md

