## Context

- `todo_ref` 存在 `inbox_advice_batches`，值為本地 `todos.id` 的十進位字串（`MytodoSink.Add` 回傳 `strconv.FormatInt`），由 `SetTodoRef` 在建議開啟中且 `todo_ref IS NULL` 時寫入一次。待辦目的地只有本地 mytodo。
- `openPredicate = status='sent' AND dismissed_at IS NULL AND resolved_at IS NULL`；目前只有重新評估（`CommitReevalResolved`、`writeGroup` 的 Resolutions）會寫 `resolved_at`。
- `ListInbox`（application/inbox/query/list.go）列出所有開啟中建議並計入 `pending_count`，不看 `todo_ref`。
- 待辦狀態只經過 `UpdateTodo.Handle` 與 `SetTodoStatus.Handle`（application/todo/command/update_todo.go）→ `todo.Repository.Update`；沒有領域事件，`TopicTodos` 只是刷新控制台。
- 已解決的建議不會被重新評估；來源的新訊息由 `selectBatches` 當成新 batch 分析（現行行為即擁有者選的「甲」）。

## Goals / Non-Goals

**Goals:** 已轉待辦的建議不算待處理；待辦完成／取消時建議收尾；重開時恢復；不誤恢復重新評估解決的建議。

**Non-Goals:** 不改外部同步、不改 Telegram 建議通知按鈕、不加資料庫觸發器。

## Decisions

### 以 resolved_by 欄位區分解決來源（dev:dba 已審）

```sql
ALTER TABLE inbox_advice_batches
  ADD COLUMN resolved_by TEXT CHECK (resolved_by IS NULL OR resolved_by IN ('reeval','todo'));
UPDATE inbox_advice_batches SET resolved_by = 'reeval' WHERE resolved_at IS NOT NULL AND resolved_by IS NULL;
```

`ADD COLUMN` 不需重建表。`resolved_at` 與 `resolved_by` 成對由寫入端保證。遷移的結構斷言與 `docs/design/go-inbox-db.md` 同步更新（schema.sql 為第一版結構，不改）。`CommitReevalResolved` 與 `writeGroup` 的 Resolutions 改為同時寫 `resolved_by = 'reeval'`。替代方案：用時間戳推斷——放棄，無法可靠區分。

### 在待辦命令的交易內同步建議（dev:dba 已審）

在 repository 新增接受 `tx` 的方法，由待辦狀態變更的同一交易呼叫，只在實際狀態轉換時執行（兩條語句本身可重複執行）：

```sql
-- done/cancelled
UPDATE inbox_advice_batches SET resolved_at = :now, resolved_by = 'todo', updated_at = :now
WHERE todo_ref = :ref AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL;
-- done/cancelled → open/doing
UPDATE inbox_advice_batches SET resolved_at = NULL, resolved_by = NULL, updated_at = :now
WHERE todo_ref = :ref AND resolved_by = 'todo' AND dismissed_at IS NULL AND status = 'sent';
```

`:ref` 以字串綁定（`strconv.FormatInt(id, 10)`），不用 `CAST`。資料量為數百列，不加索引。不重設 `reeval_watermark`。替代方案：`AFTER UPDATE OF status ON todos` 觸發器——放棄，邏輯藏在 schema 不易測試。

### 連結時已關閉即解決

目前沒有刪除待辦的功能，不處理刪除。`AcceptAdvice` 連到已存在且為 done／cancelled 的待辦（`FindInboxTodo` 重用）時，連結當下即以 `todo` 解決。

### 收件匣清單分群

`GET /api/inbox` 仍列出開啟中且有 `todo_ref` 的建議（帶 `todo_ref`），但 `pending_count` 不計；控制台把它們放在「已轉待辦 <n>」群組，列上顯示 `#<待辦編號>`。

## Implementation Contract

**行為**：見 spec「Advice follows its todo」「Inbox listing API」「Inbox list」。

**介面／資料**：新欄位 `resolved_by`；`GET /api/inbox` 欄位不變；控制台新群組。

**失敗模式**：建議同步寫入失敗時整個待辦狀態變更回滾並回報錯誤（同一交易）。

**驗收**：migration 測試（暫存 DB：新欄位、回填、CHECK、跑兩次不變）；repository 與命令單元測試涵蓋完成、取消、重開、重新評估解決不被重開、連結時已關閉；查詢測試 `pending_count`；契約測試（`GOWORK=off`）；`scripts/test-views.cjs` 已轉待辦群組。

**範圍**：在內——上述；不在內——外部同步、Telegram 按鈕、觸發器。

## Risks / Trade-offs

- [其他寫 todos 狀態的路徑漏接] → 實作時 grep 所有 `UPDATE todos` 與狀態寫入，確認都走這兩個命令。
- [舊資料 `todo_ref` 非標準格式] → 精確字串比對，非標準值不會誤配。

## Migration Plan

- 新 migration 只加欄位與回填，可重跑；執行前照例自動備份。回滾：欄位保留無害，程式回退即可。

