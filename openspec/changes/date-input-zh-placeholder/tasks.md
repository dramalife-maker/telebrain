## 1. 實作

- [x] 1.1 落實 Requirement「Empty date and time fields show Chinese placeholders」：共用規則（例如空白時以 CSS 讓 `::-webkit-datetime-edit` 透明，並以包裝元素或 `data-placeholder` 顯示中文提示；以 `input`／`change` 事件或 `:placeholder-shown` 等可行方式判斷空白；動態建立的欄位也要套用，可用事件委派或建立時呼叫共用函式）。套用到 `views/index.html` 的所有日期／時間欄位與 `views/js/schedule/rule-editor.js` 建立的欄位。不得改變 value 與送出資料；選取器照常可開。`docs/design/frontend.md` 記下規則。驗證：test-views 涵蓋待辦編輯器空白期限顯示「年/月/日」且頁面上看不到 `yyyy`、有值時提示隱藏、清空後提示回來、排程規則編輯器的時間欄位顯示「--:--」；既有日期相關情境照常通過。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `scripts/test-views.cjs` 通過；`make build` 通過；在系統匣視窗（WebView2）實際看一次空白日期欄位。
