## Why

擁有者 2026-12-22 要把前端重複的邏輯抽成共用元件，善用現有資源，提高維護性與閱讀性。盤點後他選了五項；這份 change 是其中風險低的三項：控制台與手機版收件匣各寫一份的純邏輯、總覽／行事曆／待辦三處各寫一份的「改狀態或新增加復原提示」，以及四個相同的建元素函式與約十個相同的錯誤列函式。請求工具與抽屜外殼另開 change。

## What Changes

- 新增 `views/js/shared/element.js` 的 `makeEl(tag, className, text)`，兩邊最先載入；`ctxEl`、`brainElement`、`memoElement`、`miniEl` 拿掉，呼叫處改用它。
- `views/js/core/dom.js` 新增 `setMessage(id, text)`（寫入錯誤或提示列，空白時藏起來）；各工具的 `show…Error`／`set…Error` 拿掉，改用它。
- 收件匣建議控制台與手機版共用的純邏輯搬進 `shared/advice-memo.js`、`shared/advice-send.js`：清單分組（`adviceGroups`）、討論提議的欄位與差異（`ADVICE_PROPOSAL_FIELDS`、`adviceProposalText`、`adviceProposalChanges`）、追蹤區輸入整理與空白檢查（`adviceTrackingRequest`）、已記下記憶的有效期字樣、記下後收進已處理的提示、自動代回的字樣、確認框的目的地說明（`adviceSendDestinationNodes`）、沒連上時的送出失敗文字、代發紀錄的時間行、討論輸入框的 `/reset` 指令定義。
- `views/js/planning/todos.js` 新增 `setTodoStatusWithUndo`、`todoCancelButton`、`postTodo`、`announceCreatedTodo`；總覽的勾選與取消、行事曆的狀態循環與取消、右鍵選單的改狀態與取消、總覽與行事曆的頁內新增、快速新增改用它們。
- 畫面、文字、API 與資料庫都不變。右鍵選單改狀態成功後會清掉該頁原本的錯誤列，和其他三處一致。

## Non-Goals

- 請求工具（各工具自己的 fetch 包裝）與右側抽屜外殼：另開 change。
- 分頁列、複製按鈕、時間格式、確認框搬家：這次不做。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `mini-app-ui`：共用前端邏輯的範圍加上建元素與收件匣建議的分組、提議差異、追蹤輸入、代發目的地說明與討論指令。

## Impact

- `views/js/shared/element.js`（新）、`views/js/shared/advice-memo.js`、`views/js/shared/advice-send.js`、`views/js/core/dom.js`、`views/index.html`、`views/mini/index.html`。
- `views/js/planning/{todos,overview,calendar}.js`、`views/js/inbox/{list,detail,memo,send,thread}.js`、`views/mini/{api,inbox,send,thread,…}.js` 與用到舊函式名稱的設定、情境、工作室檔案。
- 測試：`scripts/test-views.cjs`（共用檔載入順序與函式清單）、`scripts/test-mini.cjs`。
- 文件：`docs/design/frontend.md`。
