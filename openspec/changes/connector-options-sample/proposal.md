## Why

擁有者 2026-12-02 實測新增連接器：AI 建議的「專案」參數選項來源是 `list_projects`，抓取時失敗，錯誤是「選項來源的回傳在 projects 找不到清單」。AI 建議設定時只讀了 tool 說明，沒有實際呼叫過清單 tool（`SuggestConnector` 不呼叫任何 tool），所以 `list_path`、`value_path`、`label_path` 都是猜的。日誌也沒有記錄抓選項的過程。擁有者選擇：AI 建議設定時先實際呼叫一次清單 tool。

## What Changes

- AI 建議完，系統對每個帶選項來源的參數實際呼叫一次清單 tool，只呼叫判定為唯讀的 tool。判定方式：MCP 標註了 `readOnlyHint`；或沒有標 `destructiveHint`，且名稱以 `list`、`get`、`search`、`find`、`query`、`fetch` 開頭。
- 把回傳的**結構**交給 AI 再挑一次清單位置、值和顯示名稱。只給欄位名稱與型別，不給資料內容。系統用 AI 挑的位置實際解析一次，成功才採用，同時把抓到的選項帶回對話框。
- 沒呼叫、呼叫失敗或解析失敗時，保留原本猜的路徑，並說明原因。
- 找不到清單時，錯誤訊息列出回傳裡實際有清單的位置（只列路徑）。結構化內容裡找不到時，改讀文字內容的 JSON。
- 抓選項失敗時寫一筆 WARN 日誌，只記連接器、參數、tool 名稱和錯誤，不記回傳內容與金鑰。

## Non-Goals

- 不改選項快取表與同步時的抓取時機。
- 不把回傳的資料內容送給 AI。

## Impact

- 影響規格：`todo-connector-params`（ADDED 兩條）。不修改 `connector-editor-redesign` 尚未封存的「AI-suggested connector settings」。
- 影響程式：
  - `domain/todosync`：`RemoteTool` 加 annotations、`options.go`、`suggest.go` 的 prompt 與解析。
  - `application/todosync/query/suggest.go`。
  - `services` 的 MCP 工具清單讀取。
  - `views/js/settings/todo-sync.js`。
  - 測試與契約測試。
- 依賴：在 `connector-test-push-flow` 之後（已 commit）。`connector-editor-redesign` 與 `connector-test-push-flow` 的封存改成等這份完成後，擁有者再走一次。
