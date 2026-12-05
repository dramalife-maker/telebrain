## 1. 月視圖列數

- [x] 1.1 落實 `daily-planning`「Month calendar」：`views/js/planning/calendar.js` 的 `renderMonthCal` 由固定 42 格改為依月份實際週數（1 號所在週的週日到月底所在週的週六），格子高度依列數平均分配（`views/css/pages.css`）；行事曆資料請求範圍跟著顯示範圍。驗證：`scripts/test-views.cjs` 涵蓋「Rows follow the month」表格三列（2026-02 為 4 列、2026-12 為 5 列、2026-08 為 6 列）與既有月視圖情境；「Narrow window」仍通過。
- [x] 1.2 [after: 1.1] `CHANGELOG.md` Unreleased 一句白話；`scripts/test-views.cjs` 全部通過。

## 2. 擁有者驗收

- [x] 2.1 [after: 1.2] 擁有者在行事曆看本月：只有這個月實際跨的週數，格子比原本大。（擁有者已驗收 2026-12-05）

