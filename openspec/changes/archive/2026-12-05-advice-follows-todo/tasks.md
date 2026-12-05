## 1. 資料庫

- [x] 1.1 依 design「以 resolved_by 欄位區分解決來源」新增 migration（加 `resolved_by` 欄位、回填 `reeval`），同步遷移結構斷言與（schema.sql 是第一版結構、後續重建遷移會覆蓋，不改） `docs/design/go-inbox-db.md`；`CommitReevalResolved` 與 `writeGroup` 的 Resolutions 同時寫 `resolved_by = 'reeval'`。驗證：`cmd/rdbms/migrate` 測試（暫存資料庫）涵蓋欄位存在、CHECK 拒絕其他值、既有已解決列回填 `reeval`、跑兩次無變化；重新評估單元測試斷言寫入 `reeval`。

## 2. 待辦連動

- [x] 2.1 [after: 1.1] 落實 `inbox-http-api`「Advice follows its todo」：repository 新增接受 tx 的解決／重開方法（design「在待辦命令的交易內同步建議」的兩條 UPDATE；「連結時已關閉即解決」）；`UpdateTodo`、`SetTodoStatus` 在同一交易、僅在實際狀態轉換時呼叫；`AcceptAdvice` 連到已關閉待辦時立即解決；先 grep 確認沒有其他寫 todos 狀態的路徑。驗證：單元測試涵蓋「Todo done resolves the advice」「Reopening the todo reopens the advice」「Re-evaluation resolution stays」、取消也會解決、連結時已關閉即解決、同步失敗時待辦變更回滾；「New message after resolution becomes a new advice」以現行 inbox 測試鎖定（已解決不重新評估、新訊息成為新 batch）。
- [x] 2.2 [after: 1.1] 落實「Inbox listing API」：`pending_count` 不計有 `todo_ref` 的建議；「Advice delivery and dismissal times」的 `resolved_by` 規則。驗證：查詢單元測試「Advice added to todos is not pending」；契約測試（`GOWORK=off`）涵蓋待辦完成後 `GET /api/inbox` 不再列出該建議，全綠。

- [x] 2.3 [after: 2.1] 擁有者 2026-12-05 決定：助理用 MCP `mytodo_add` 帶 `advice_id` 建立待辦時，若該建議開啟中且沒有 `todo_ref`，同一交易寫入 `todo_ref`（沿用 `SetTodoRef` 條件，不覆蓋既有值）；建立時待辦即為已關閉則照 2.1 立即解決。升級前已關閉的舊建議不回補。驗證：單元測試涵蓋「Todo created by the assistant links the advice」、已有 `todo_ref` 不被覆蓋、建議已解決或已略過時不寫入。

## 3. 控制台

- [x] 3.1 [after: 2.2] 落實 `inbox-console`「Inbox list」：清單新增「已轉待辦 <n>」群組（design「收件匣清單分群」），列上顯示 `#<待辦編號>`，不計入待處理數字。驗證：`scripts/test-views.cjs` 涵蓋「Advice added to todos moves to its own group」，既有收件匣情境通過。

## 4. 文件與整體驗證

- [x] 4.1 [after: 2.1, 3.1] `AGENTS.md` 收件匣段落記錄建議與待辦連動；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者把建議 #197 的待辦（或另一則已轉待辦的建議）標為完成，建議離開收件匣；再把待辦改回未完成，建議回到「已轉待辦」。（擁有者已驗收 2026-12-05）

