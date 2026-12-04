## Why

控制台約 240 個按鈕幾乎都是純文字，畫面擠、重複動作（編輯、刪除、取消）不易一眼辨認。擁有者希望盡量改用圖示，並用顏色區分危險與肯定的動作。原型 `icons-c` 已經擁有者確認。

## What Changes

- 新增共用圖示：一份內嵌 SVG 圖示表與一個產生按鈕的函式，取代各處手寫的 SVG 與 ＋ ← ▸ 等文字符號。
- 按鈕分三類：只有圖示（重複、一看就懂的動作）、圖示加文字（主要或有後果的動作）、維持文字（導覽分頁、選項、長句）。
- 只有圖示的按鈕滑鼠移上去或取得焦點時顯示文字提示，讀屏名稱沿用原本的按鈕文字。
- 顏色：刪除、取消、放棄、停用為紅；啟用為綠；確定為藍；其他一般動作為灰。抽屜與對話框的關閉 ✕ 為灰。
- 頂端導覽改為圖示加文字。

## Non-Goals

- 不改按鈕的行為、位置與流程。
- 不改設定側欄、分頁、單選選項、設定精靈步驟說明的文字。
- 不引入圖示字型或外部套件。

## Capabilities

### New Capabilities

- `console-icon-buttons`: 控制台按鈕的圖示、分類、提示、讀屏名稱與顏色規則。

### Modified Capabilities

(none)

## Impact

- Affected specs: console-icon-buttons（新增）
- Affected code: views/index.html、views/css/shell.css、views/css/pages.css、views/js/shell/、views/js/planning/、views/js/inbox/、views/js/schedule/、views/js/data/、views/js/settings/、scripts/test-views.cjs、docs/design/frontend.md、CHANGELOG.md

