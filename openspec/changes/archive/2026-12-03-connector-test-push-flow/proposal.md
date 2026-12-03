## Why

擁有者 2026-12-02 在系統匣實測新增連接器，卡在「試推一筆」：

- 參數（例如「專案」）的選項要先儲存連接器才會抓；沒存之前預設值只能手打。
- 試推會先把新連接器存起來，但存完畫面沒重畫，「重新抓取」不會出現，要關掉對話框再打開。
- 編輯既有連接器時，試推不會先存剛改的內容，推出去用的是舊設定。
- 試推的範例待辦不帶參數值（`ConnectionTestFields` 只有標題與狀態），`{{param.*}}` 一律是空白，連預設值都不用；必填的「專案」推出去必定是空的。

## What Changes

- 新增 `POST /api/todo-connectors/options-preview`：用對話框目前的網址、金鑰（規則同 `POST /api/todo-connectors/tools`）與參數的 `options_source` 呼叫外部 tool，回傳整理後的選項；不建立、不修改連接器，也不寫選項快取。
- 對話框：AI 建議完自動為每個有選項來源的參數抓選項，預設值變成下拉；尚未儲存的參數也有「抓取選項」按鈕。
- 試推與預覽前一律先儲存對話框目前內容（新連接器存成未啟用，既有連接器存目前修改、不改啟用狀態）；存完重畫參數列。
- 試推確認對話框列出連接器的每個參數，預填預設值，有選項時是下拉，可在這裡改值。
- `POST /api/todo-connectors/{id}/test-push` 接受選填的 `params`；範例待辦的參數值依序取 `params` 的非空值、連接器預設值、空白；必填參數仍為空時回 400 並列出缺少的參數名稱，不呼叫外部服務。

- 連接器對話框與更新日誌視窗右上角的關閉按鈕改成同一種 X 圖示（擁有者 2026-12-02 要求），保留「關閉」無障礙名稱。

## Non-Goals

- 不改選項快取的表結構與同步時的抓取時機。
- 不改正式同步的參數解析規則。

## Impact

- 影響規格：`todo-connector-params`（ADDED 兩條）、`settings-web-ui`（ADDED 一條）。
- 影響程式：`controllers/todosync`、`application/todosync/query`（options preview、test push 參數）、`routers/console.go`、`views/js/settings/todo-sync.js`、`scripts/test-views.cjs`、契約測試。
- 依賴：`settings-redesign` 之後做（連接器前端檔案相同，不可並行）。`connector-editor-redesign` 的 4.1 實測改在本 change 完成後一起走。
