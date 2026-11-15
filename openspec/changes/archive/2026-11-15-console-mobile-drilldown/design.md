## Context

- 四個清單 → 詳情工具：設定（`#view-settings .main.list-detail`，分組選取在 settings JS）、排程（`#view-schedule.list-detail`，`selectSchedule`）、情境（`#view-data.list-detail`，`showDataSection`）、收件匣（`#view-inbox.list-detail`，`selectedInboxSection`）。
- 網址以 `view`／`section` 記錄目前工具與選取，`writeView` 使用 `history.replaceState`（`src/static/js/shell/url.js`）。
- `pages.css` 在 `@media (max-width: 799px)` 把四個工具的 `.list-detail` 改為 `flex-direction: column` 堆疊，與規格的 800px 一致；本變更不動此斷點。
- 手機版設計稿為空，modern-web-guidance `stack-drill-down` 指南提供點進去／返回的通用規則。

## Goals / Non-Goals

**Goals:**

- 手機寬度下清單與詳情一次只顯示一個，返回操作符合系統習慣。

**Non-Goals:**

- 滑動返回與轉場動畫、總覽與行事曆、桌面版版面。

## Decisions

### 共用控制模組

新增 `src/static/js/shell/drilldown.js`：

- `const DRILLDOWN_QUERY = window.matchMedia('(max-width: 640px)')`。
- `drilldownOpen(tool)`：在窄螢幕時對該工具的 `.list-detail` 加上 `data-drill="detail"`，記錄清單捲動位置與觸發項目，`history.pushState({ drill: tool }, '', <目前網址>)`，焦點移到詳情的返回鈕。寬螢幕時不做事。
- `drilldownBack(tool)`：移除 `data-drill`，恢復清單捲動位置，焦點回到觸發項目；若目前歷史狀態是本模組 push 的，呼叫 `history.back()`，由 `popstate` 處理畫面。
- `popstate`：狀態沒有 `drill` 而畫面在詳情 → 回到清單；狀態有 `drill` 而畫面在清單 → 進入詳情（前進）。
- `DRILLDOWN_QUERY` `change`：跨到寬螢幕時移除 `data-drill`（雙欄同時顯示）；跨到窄螢幕且網址有選取時進入詳情。
- 各工具的選取函式（`selectSchedule`、`showDataSection`、設定分組切換、收件匣選取）在使用者主動選取時呼叫 `drilldownOpen`；由網址還原或輪詢觸發的選取不呼叫（不新增瀏覽紀錄），但窄螢幕且網址有選取時直接以 `data-drill="detail"` 顯示詳情。

### 返回鈕

每個詳情欄頂端新增 `<button type="button" class="drill-back">← <清單名稱></button>`，只在 `max-width: 640px` 顯示；可見文字即名稱（`← 排程` 等），不另加不同的 `aria-label`。

### 隱藏欄

CSS：`@media (max-width: 640px)` 下，`.list-detail:not([data-drill="detail"]) > .list-detail-body` 與 `.list-detail[data-drill="detail"] > .list-detail-list` 設 `display: none`（同時移出無障礙樹與焦點順序）。

## Implementation Contract

**Behavior**：見規格與 proposal。

**Interface**：全域 `drilldownOpen(tool)`、`drilldownBack(tool)`、`isDrilldownViewport()`；`drilldown.js` 於 `index.html` 在 `shell/nav.js` 之後、各工具 JS 之前載入。

**Failure modes**：`history.state` 非本模組建立時返回鈕只切換畫面，不呼叫 `history.back()`（避免離開控制台）。

**Acceptance criteria**

- `node scripts/test-control-panel.cjs`（390／700／1440 寬）：四個工具在 390 寬點進去只顯示詳情與正確返回文字（規格範例表）、返回鈕與 `page.goBack()` 皆回清單、捲動位置恢復、焦點回到原項目、網址帶選取直接開詳情、隱藏欄不在焦點順序中、700 寬堆疊、1440 寬雙欄、從 390 調到 1440 保留選取、390 寬無文件層級水平溢位。
- 既有版面與各頁測試期望值不變；既有在 390 寬檢查「清單在詳情上方」的測試，因 640px 以下改為單欄而需改為 700 寬或改為點進去的斷言（規格變更所致）。

**Scope boundaries**

- In：`src/static/` 的 drilldown 模組、四工具選取掛勾、CSS、測試、文件。
- Out：手勢、動畫、總覽、行事曆、後端。

## Risks / Trade-offs

- [選取掛勾分散在四個工具] → 只在使用者主動選取的路徑呼叫 `drilldownOpen`，網址還原與輪詢路徑不呼叫，以測試鎖定。
- [既有窄螢幕測試以 390 寬斷言堆疊] → 隨規格改為 700 寬或點進去斷言，其他測試期望不變。

