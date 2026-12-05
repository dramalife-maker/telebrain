## Why

建議加入待辦後仍留在收件匣「待處理」，待辦完成時建議也不會收尾，擁有者要自己再略過一次（實例 #197）。擁有者決定（A＋甲）：轉成待辦就由待辦追蹤，待辦完成或取消時建議自動收尾，重開時跟著恢復；收尾後對方有新進展照常開新建議。

## What Changes

- 加入待辦的開啟中建議不再計入 `pending_count`，收件匣清單改放在「已轉待辦 <n>」群組，列上顯示 `#<待辦編號>`。
- 待辦變成 done 或 cancelled 時，同一交易內把連結的開啟中建議標為已解決（`resolved_by = 'todo'`）。
- 待辦從 done／cancelled 回到 open／doing 時，只把「由待辦解決」且未略過的建議恢復為開啟；由重新評估解決的不動。
- 連結到已完成或已取消的待辦時，連結當下就解決建議。
- 新增欄位 `inbox_advice_batches.resolved_by`（`reeval`／`todo`），既有已解決的列回填 `reeval`；重新評估的寫入改為同時寫 `resolved_by = 'reeval'`。
- 已解決的建議不再重新評估；來源聊天之後的相關訊息照現行流程當成新訊息，可能產生新建議（不需改動，以規格與測試鎖定）。

## Non-Goals

- 不把待辦的狀態寫回外部同步系統以外的地方；外部同步不寫回本地待辦狀態，不受影響。
- 不改 Telegram 建議通知的按鈕文字。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-http-api`: 新增「Advice follows its todo」；「Advice delivery and dismissal times」加入 `resolved_by`；「Inbox listing API」不把已轉待辦的建議算進 `pending_count`。
- `inbox-console`: 「Inbox list」新增「已轉待辦」群組。

## Impact

- Affected specs: inbox-http-api, inbox-console
- Affected code: cmd/rdbms/migrate/files（新 migration）, database/repository/inbox_advice.go, database/repository/todo.go, application/todo/command/update_todo.go, application/inbox/command/advice.go, application/inbox/query/list.go, views/js/inbox/list.js, scripts/test-views.cjs, docs/design/go-inbox-db.md, contract-tests, AGENTS.md, CHANGELOG.md

