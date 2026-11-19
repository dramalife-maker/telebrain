## Why

設定頁「外部同步」的連接器編輯器把名稱、網址、token、兩組工具與 JSON 範本、外部編號路徑、四個狀態對應與額外參數，共約 18 個欄位平鋪在同步設定下方，沒有邊界也沒有分組；「讀取工具清單」「讓 AI 幫我填」等填好網址就該用的動作卻放在最底部。使用者反映排版難看、資料太多一路往下長，要求改善。使用者選擇以右側抽屜承載、步驟精靈的方式呈現。

## What Changes

- 連接器編輯器移出頁面內文，改為從右側滑出的抽屜（`新增連接器`／`編輯連接器：<名稱>`），同步間隔、預設連接器、類型對應與連接器清單仍留在頁面上。
- 抽屜內分 5 步：`連線`、`工具`、`狀態`、`參數`、`確認`，上方為步驟列，底部為固定的上一步／下一步列。
- `讓 AI 幫我填` 放在第 1 步；AI 填寫成功後自動進第 2 步供檢查。
- 狀態對應的 4 個欄位改為 2×2 格線。
- 第 5 步顯示各步摘要，並提供 `預覽參數`、`試推一筆`、`儲存連接器`。
- 編輯既有連接器時，步驟列可直接跳到任一步；新增時只能跳到已走過的步驟。
- 儲存失敗時自動跳到出錯欄位所在的步驟。
- 有未儲存變更時關閉抽屜，先以共用確認對話框詢問是否捨棄。

## Non-Goals

- 改變任何連接器 API、驗證規則或欄位內容。
- 改版同步間隔、預設連接器、類型對應與連接器清單的排版。
- 其他設定頁區塊改用抽屜。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`：連接器編輯器改為右側抽屜中的步驟精靈。

## Impact

- Affected specs: settings-web-ui
- Affected code:
  - Modified: src/static/index.html, src/static/js/settings/todo-sync.js, src/static/css/pages.css, scripts/test-control-panel.cjs
  - New: none
  - Removed: none
- 純前端；不需重啟，重新整理頁面即生效。
