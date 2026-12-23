## 1. 小工具

- [x] 1.1 `shared/element.js` 的 `makeEl` 取代 `ctxEl`、`brainElement`、`memoElement`、`miniEl`；兩個頁面最先載入它。驗證：`desktop loads the shared logic first and still has every function that moved there`、`mini page has no inline script or style and loads only its own files`。
- [x] 1.2 `core/dom.js` 的 `setMessage` 取代各工具的 `show…Error`／`set…Error`。驗證：`scripts/test-views.cjs` 全部通過。

## 2. 收件匣共用邏輯

- [x] 2.1 清單分組、提議欄位與差異、追蹤輸入檢查、記憶有效期字樣、記下後的提示、自動代回字樣搬進 `shared/advice-memo.js`，控制台與手機版改用。驗證：`scripts/test-views.cjs` 的 inbox 案例、`scripts/test-mini.cjs`。
- [x] 2.2 代發確認框的目的地說明、沒連上的失敗文字、代發紀錄時間行、`/reset` 指令定義搬進 `shared/advice-send.js`，兩邊改用。驗證：同上。

## 3. 待辦狀態與復原

- [x] 3.1 `setTodoStatusWithUndo`、`todoCancelButton`、`postTodo`、`announceCreatedTodo`，總覽、行事曆、右鍵選單與快速新增改用。驗證：`scripts/test-views.cjs` 的 overview、calendar、todo 案例。

## 4. 文件與檢查

- [x] 4.1 `docs/design/frontend.md`。
- [x] 4.2 `make test`、`make linter`、`node scripts/test-mini.cjs`、`node scripts/test-views.cjs`（`TZ=Asia/Taipei`）。
