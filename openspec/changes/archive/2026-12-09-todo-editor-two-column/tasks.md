## 1. 實作

- [x] 1.1 落實 daily-planning「Todo editor dialog」的雙欄版面與 todo-connector-params「Parameter editing in the settings page and console」的參數表格（design「Decisions」，照 `dist/proto/todo-editor.html`）。驗證：`scripts/test-views.cjs` 涵蓋 spec 情境「Edit a todo's parameter in the console」「No connector still shows stored params」「Choose a project from cached options」「Remove an extra key」「Duplicate key blocks saving」，以及雙欄／單欄、看 JSON、換類型保留；既有參數測試更新。

- [x] 1.3 [after: 1.1] 來源行：收件匣建議時顯示可點的「收件匣建議 #<id> <標題>」，該建議另有其他待辦時附「（這張建議另有待辦 #12）」；`看 JSON` 改圖示優先。驗證：test-views 涵蓋來源行兩種情況與 JSON 切換鈕。
- [x] 1.2 [after: 1.1] 落實 mini-app-ui「Mini App todo sheet shows a parameter table」（design「手機版」）。驗證：`scripts/test-mini.cjs` 涵蓋「Edit a parameter on the phone」「Remove an extra key on the phone」；閘道允許清單測試確認回應不含 token／URL。

- [x] 1.4 [after: 1.2] 參數刪除鈕只留 aria-label，不顯示 tooltip（擁有者 2026-12-09：tooltip 被彈窗右緣切掉）；控制台與手機都一樣，不改 setButtonLabel 的全域行為。驗證：test-views 斷言刪除鈕沒有 data-tip。

- [x] 1.5 [after: 1.4] 手機編輯待辦改兩段：類型下面先放備註（至少 6 行、隨內容長高），參數表格收進可展開的「參數（N）」區塊，預設收合，必填連接器參數空白時自動展開（擁有者 2026-12-09：備註太擠、使用者重點在備註）。驗證：`scripts/test-mini.cjs` 涵蓋「Note comes first and parameters are folded」與必填空白自動展開。

- [x] 1.6 [after: 1.5] 手機編輯待辦在參數區塊下、儲存上方加來源行（照原型 dist/proto/mini-todo-sheet.html）：收件匣建議時顯示「來源：收件匣建議 #<id> <標題>」，另有待辦時附「（另有待辦 #12）」；資料沿用 Mini App 允許清單中既有的 `GET /inbox/advice/:id`（擁有者專用的 Mini App 本來就能讀完整建議，不另加縮減路由）。驗證：test-mini 涵蓋兩種來源行。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] `CHANGELOG.md` Changed 一句白話（編輯待辦改成左右兩欄，參數用表格列出全部 key，可以新增、改名、刪除）；`make build`、`make test`、test-views、test-mini 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者打開有參數的待辦，在表格裡新增、修改、刪除參數並儲存。