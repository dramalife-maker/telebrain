## 1. 討論面板

- [x] 1.1 實作「Advice discussion panel」：新增 `src/static/js/inbox/thread.js`（`renderAdviceThread`、`refreshAdviceThread`、`stopAdviceThread`），建議詳情改兩欄 flex-wrap（設計「版面」），訊息區 `column-reverse`、日期分隔、左右排列與來源註記、空狀態、`textContent` 插入（設計「訊息呈現」），隨 `refreshShell` 輪詢與 `有新訊息`（設計「輪詢與思考中」）。驗證：`scripts/test-control-panel.cjs` 涵蓋 Messages grouped by date、Reading history keeps its place、空狀態、候選不顯示面板、訊息含 `<b>` 以文字顯示。
- [x] 1.2 [after: 1.1] 實作「Send a message from the discussion panel」（設計「輸入與送出」）：textarea `field-sizing: content` 與上下限、Enter／Shift+Enter、輸入法組字判斷、送出流程與思考中、失敗保留輸入。驗證：測試涵蓋 Enter while composing（以 `isComposing` 與 `keyCode 229` 各一）、Send and wait、空白不送出、送出失敗。

## 2. 提議與已回答

- [x] 2.1 [after: 1.1] 實作「Adopt a proposed draft」（設計「草稿提議與差異」）：`detail.js` 提議區、字元級差異標示、4000 字上限、採用與保留。驗證：測試涵蓋 Adopt、保留原本、超長草稿不標示、adopt 失敗顯示錯誤。
- [x] 2.2 [after: 2.1] 實作「Answered questions」（設計「已回答」）。驗證：測試涵蓋 One answered question。

## 3. 文件與驗收

- [x] 3.1 [after: 1.2, 2.2] `docs/design/frontend.md` 加入 `inbox/thread.js` 與載入順序；`docs/design/implementation-gap.md` 收件匣討論面板標示完成；`node scripts/test-control-panel.cjs` 與 `cargo test` 通過；以真實後端只讀開啟一則建議（不得送出訊息、不得採用或保留提議），1440／1024／390 截圖存 repo 外並確認無文件層級水平溢位。
