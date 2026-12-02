## Why

擁有者 2026-12-02 回報：空白的日期欄位顯示「yyyy/月/dd」，英中混雜。這是瀏覽器內建 `<input type="date">`（以及 `time`、`datetime-local`）的空白提示，格式取決於瀏覽器／WebView2 的語系，頁面的 `lang="zh-Hant"` 控制不了，不同環境會出現不同組合。

## What Changes

- 控制台所有日期與時間欄位（`views/index.html` 與 `views/js/schedule/rule-editor.js` 動態建立的，共約 9 處）在空白且未聚焦時，隱藏瀏覽器的提示文字，改顯示固定中文提示：日期「年/月/日」、日期時間「年/月/日 --:--」、時間「--:--」。聚焦或有值時照常顯示瀏覽器的欄位格式與選取器。
- 做成共用的前端元件或 CSS／JS 規則，新增的日期欄位自動套用；不改欄位值格式、不改送出的資料。

## Non-Goals

- 改用第三方日期選擇器；改 WebView2 語系。

## Impact

- 影響規格：`control-console-shell`。
- 影響程式：`views/css/`、`views/js/core/`（共用規則）、`views/index.html`、`views/js/schedule/rule-editor.js`、`scripts/test-views.cjs`、`docs/design/frontend.md`。
