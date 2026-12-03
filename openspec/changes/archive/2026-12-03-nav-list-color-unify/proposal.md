## Why

擁有者比較收件匣、自動化、情境、設定四頁後，發現左側清單欄配色不一致：情境是灰底清單、選中項目白底；收件匣與設定是白底清單、選中淡藍底加藍色左線；自動化的分類欄是頁面底色、選中淡藍底藍字。擁有者看過原型後選擇以情境的樣式統一。

## What Changes

比照情境（`#context-nav`）的樣式，套用到三個清單欄：

- 收件匣左欄 `#inbox-nav`、設定左欄（`#view-settings` 的 `nav.side`）、自動化分類欄 `#automation-side`：背景改為 `var(--nav)`。
- 這三欄裡的項目：一般狀態透明、無左側色線、圓角 6px，左右各內縮 8px（與情境相同）；滑過時 `var(--nav-hover)`；選中時 `var(--surface)` 白底、粗體、文字 `var(--text)`，不用淡藍底、藍字或左側色線。
- 自動化的排程清單 `#schedule-nav`（第二欄）維持白底與現有的淡藍底＋左線選中樣式，不變。
- 鍵盤焦點外框（`:focus-visible`）維持現狀。
- 窄螢幕版面（各頁既有的 media query）同樣套用新顏色，不改排版。

驗證：`scripts/test-views.cjs` 新增情境，量測三欄背景色等於 `--nav` 的值、選中項目背景等於 `--surface` 且沒有左側色線、情境欄不變、`#schedule-nav` 仍為白底；全部情境通過。並截圖收件匣、自動化、設定三頁（1874×930 與 390 寬）檢查選中項目內縮與對比。擁有者重啟後目視驗收。

## Non-Goals

- 不改情境頁本身。
- 不改自動化排程清單、右側內容區、卡片與按鈕的配色。
- 不新增或改名色彩 token。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: views/css/pages.css, views/css/shell.css（若清單項目樣式定義在此）, scripts/test-views.cjs, CHANGELOG.md
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
