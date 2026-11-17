## Why

待辦有了類型後，行事曆會混著工作與生活的待辦。運營者想在行事曆上快速只看某些類型，而且要一眼看到所有類型的開關狀態，不要藏在下拉選單裡。

## What Changes

- 行事曆月份標題列下方、狀態圖例左側，顯示每個類型的切換標籤；點一下變灰並隱藏該類型的待辦，再點一下恢復。
- 當月有無類型待辦時，多一個「無類型」標籤。
- 篩選同時套用到月曆格、選定日明細與未排日期清單；排程不受影響；總覽不受影響。
- 關掉的類型記在瀏覽器本機，重新整理後保留；新類型預設顯示。
- 全部關掉時顯示「已隱藏所有類型」與「全部顯示」。

## Non-Goals

- 不改後端 API。
- 不篩選排程，也不篩選總覽。
- 不在不同瀏覽器之間同步篩選狀態。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `daily-planning`：行事曆新增類型篩選。

## Impact

- 前端：src/static/index.html、src/static/js/planning/calendar.js（必要時 todos.js）、src/static/css/pages.css、scripts/test-control-panel.cjs。