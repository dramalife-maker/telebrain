## Why

編輯待辦對話框（`#todo-editor-dialog`）的輸入框、下拉選單與日期欄位使用瀏覽器預設外觀，與控制台其他表單（設定頁 `.row` 輸入框、快速新增卡片）的風格不一致；十多個欄位等距直排，開始與期限的日期、時間各佔一行，畫面零散。

## What Changes

- 對話框內的文字輸入、多行文字、下拉選單、日期與時間欄位改用與設定頁 `.row` 輸入框相同的外觀：`var(--input)` 底色、`var(--input-border)` 邊框、`var(--radius-input)` 圓角、相同內距與字級，focus 時邊框為 `var(--text)`，錯誤時為 `var(--danger)`。
- 欄位分組：每個欄位的標籤緊貼其輸入框，欄位之間的間距大於標籤與輸入框的間距；開始日期與開始時間並排成一列、期限日期與期限時間並排成一列，窄螢幕（390px）時改為上下排列。
- 標籤使用與設定頁一致的字級與顏色；來源與完成時間以次要文字集中顯示在按鈕列上方。
- 外框、標題與按鈕列沿用 `#settings-apply-dialog` 的既有樣式。
- 欄位 id、標籤文字、行為與既有測試期望都不變。

## Non-Goals

- 不改對話框的功能、欄位或文字。
- 不改其他頁面的樣式。

## Impact

- Affected specs: none
- Affected code: src/static/index.html（必要的分組外層）、src/static/css/pages.css、scripts/test-control-panel.cjs