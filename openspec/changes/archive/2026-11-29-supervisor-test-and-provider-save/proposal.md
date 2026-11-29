## Why

兩個小問題，一起處理：

1. `Test_Supervisor_StartsTheInboxAfterTelegram` 偶發失敗，訊息是 `telegram hello: sendMessage: context canceled`。紀錄見 `.claude/docs/problems/go-supervisor-inbox-test-cancel.md`，初判是測試在問候還沒送完時就取消了 context。
2. `ai-provider-entity` 驗收時發現：設定 API 在同一次存檔裡互換兩個 Provider 的名稱，或改動 id，會撞到 `providers.name` 的 UNIQUE 約束，回傳 HTTP 500。畫面不會這樣操作，但 API 應該回明確的錯誤，或者正確完成。

## What Changes

- 測試改成等問候送出後才取消，並用延遲注入做出決定性重現。
- Provider 存檔：同一次存檔互換名稱時要正確完成（例如先改成暫存名稱，再改成目標名稱，全在同一個交易內）；id 不存在、或同一次存檔中名稱重複時，回 HTTP 400 和欄位錯誤，不回 500。

## Impact

- 影響規格：`settings-sqlite-store`。
- 影響程式：`services/supervisor` 的測試、`database/repository/settings.go`、`application/settings`。
