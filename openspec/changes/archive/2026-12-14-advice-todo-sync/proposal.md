## Why

從建議開成待辦後，建議還會因對方回覆、討論採用提議、待釐清問題被回答而更新，但待辦內文停在建立當下；重新評估自動開的待辦甚至沒有內文。擁有者要待辦跟上有意義的進展（例如問題被回答），但完成與否仍由待辦狀態處理。

## What Changes

- 重新評估自動開的待辦，內文改用與「加入待辦」相同的格式（摘要、下一步、待釐清、`---`、原始訊息）。
- 由建議整份轉成的待辦（「加入待辦」與重新評估自動開的）記下「上次自動寫入的內容」；之後建議內容變動（重新評估帶進新訊息、採用討論提議、待釐清問題被回答）時，若待辦未完成／未取消、且內文仍等於上次自動寫入的內容，就改寫成最新內容：問題後接答案、頂端一行「MM/DD HH:MM 依建議更新」（擁有者時區），原始訊息照原樣；內容沒變就不寫。
- 擁有者改過內文的待辦停止自動更新；控制台待辦顯示「你改過內文，已停止自動更新」與「恢復自動更新」按鈕（以建議最新內容覆蓋並恢復）。上線前建立的待辦沒有紀錄，不自動更新，可按「恢復自動更新」納入。
- 標題不動；期限只在待辦沒有期限時補上。不另外發通知。
- 資料表 `inbox_advice_todos` 加 `auto_content`、`auto_synced_at`（migration 1797400000，dev:dba 已審）。

## Capabilities

### New Capabilities

- `advice-todo-sync`: 由建議轉成的待辦內文隨建議進展自動更新，以及停止／恢復規則。

### Modified Capabilities

（無）

## Impact

- `cmd/rdbms/migrate/files/1797400000_*.go`、`cmd/rdbms/migrate/version.go`、`database/repository/inbox_advice.go`、`database/repository/inbox_advice_todo.go`、`database/repository/todo.go`、`domain/inbox/advice_todo.go`、`application/inbox/command/advice.go`、`services/inbox/advice_close.go`、控制台待辦 API 與 `views/js/planning/`（待辦編輯畫面）、`CHANGELOG.md`。
