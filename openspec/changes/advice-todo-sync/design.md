## Context

- 建議轉待辦：`AcceptAdvice`（`application/inbox/command/advice.go`）用 `inbox.AdviceTodo(result, origin)` 產生標題與內文；重新評估自動開的待辦在 `services/inbox/advice_close.go` 的 `addTodo`，目前只給標題與期限、沒有內文。
- 建議內容變動的寫入點：`CommitReevalUpdate`、`AdoptDraft`、答案寫入 `answers_json`（皆在 `database/repository/inbox_advice.go`）。
- 連結表 `inbox_advice_todos`（migration 1796700000）：`WITHOUT ROWID`、PK `(advice_id, todo_id)`、`UNIQUE(todo_id)`、兩邊 `ON DELETE CASCADE`；`schema.sql` 沒有這張表。
- 擁有者 2026-12-14 grill-me 定案七題（見 proposal）。

## Goals / Non-Goals

**Goals:** 重新評估自動待辦有完整內文；整份轉成的待辦隨建議進展更新；擁有者改過的不被蓋掉；可手動恢復。

**Non-Goals:** 改標題、覆蓋既有期限、更新討論拆出的子任務、更新已完成／已取消的待辦、自動納入上線前的待辦、另發通知、同步回覆草稿／結案／分類／備忘。

## Decisions

### 同步紀錄欄位

dev:dba 已審（APPROVE WITH CHANGES，已併入）。新 migration `1797400000`（`DependsOn: 1797300000`），每個 `ADD COLUMN` 先以 `pragma_table_info` 檢查（可重跑）：

```sql
ALTER TABLE inbox_advice_todos ADD COLUMN auto_content TEXT;
ALTER TABLE inbox_advice_todos ADD COLUMN auto_synced_at TEXT
    CHECK ((auto_content IS NULL) = (auto_synced_at IS NULL));
```

`schema.sql` 不動。若 modernc 拒絕帶跨欄位 CHECK 的 ADD COLUMN，拿掉 CHECK、不重建表。不回填。

狀態由讀取時推算，不另存旗標：`auto_content` 為 NULL＝從沒同步；等於 `todos.content`＝同步中；不等＝擁有者改過、已停止。擁有者把內文改回與紀錄完全相同時會自動恢復同步（接受此行為）。已完成／已取消的待辦一律不寫。

`linkAdviceTodo` 搬移連結時是 DELETE＋INSERT，新欄位回到 NULL（搬到別的建議就不再同步，符合預期）；討論拆出的子任務經同一 INSERT，預設 NULL。

### 待辦內文的產生

新增純函式（domain）：由建議 `result_json`、`answers_json` 與來源訊息的 origin（`TodoContent`）組出完整內文：
- 摘要、下一步、待釐清（每題 `- 問題`；已有答案時 `- 問題 → 答案`），空段省略；接 `---\n原始訊息\n` + origin。
- 同步改寫時頂端加一行 `MM/DD HH:MM 依建議更新`（擁有者設定的時區，不用 UTC）；首次建立不加。
- 一律整份重建，不在既有文字上切 `---`（摘要或原文本身可能含 `---`）。
- 寫入值與 `auto_content` 必須是同一個字串（經過 todo 寫入路徑同樣的正規化後）。

### 原始訊息的來源

建立待辦時把 origin 原文（`TodoContent` 的結果）存進該待辦 `source` JSON 的 `origin` 鍵，不改 DB。同步與恢復一律用這份原文，不重讀訊息紀錄（重新評估後「最新一則」會變，紀錄也會過保留期）。沒有 `origin` 的舊待辦按「恢復自動更新」時，才用訊息紀錄重組；紀錄已不存在時恢復回 409 並說明原因。

### 建立時記錄

`AcceptAdvice` 實際是兩個交易（`AddCandidate` 建待辦、`SetTodoRef` 建連結）：紀錄寫在建連結的交易，且只在待辦內文仍等於要記錄的值時才寫（沿用既有待辦時不誤記）。重新評估的 `addTodo` 在建立待辦與連結的同一交易內寫入。`addTodo` 的內文改用上面的函式（標題維持 AI 的標題）。連結沒建立（`linked=false`）時不記錄。

### 建議變動時同步

在 `CommitReevalUpdate`、`CommitGroupReeval`、`AdoptDraft`、答案寫入的同一個 `BEGIN IMMEDIATE` 交易內，對每個連到該建議的待辦執行（不在交易內呼叫 AI 或網路）：

```sql
UPDATE todos SET content = :new, due_at = COALESCE(due_at, :due), updated_at = :now
WHERE id = :todo AND status NOT IN ('done','cancelled')
  AND content = (SELECT auto_content FROM inbox_advice_todos WHERE todo_id = :todo);
-- 影響 1 列才接著：
UPDATE inbox_advice_todos SET auto_content = :new, auto_synced_at = :now
WHERE todo_id = :todo AND auto_content IS NOT NULL;
```

「內容沒變就不寫」：執行前先比對新內容與 `auto_content`（兩者都去掉頂端時間戳那行），相同就略過該待辦，不寫、不加時間戳。寫入走 todo repository 的寫入路徑（或共用方法），確保事件通知、`updated_at` 與既有觀察者照常運作。`:due` 只有建議結果帶期限時才給，否則保持原值。

### 停止與恢復

- 控制台待辦 API（讀單一待辦）回傳 `advice_sync`：`none`（沒有紀錄）／`syncing`／`stopped`；只有連到建議的待辦才有此欄。
- `POST /api/todos/:id/advice-sync/resume`：待辦須未完成／未取消，否則 409；以建議最新內容整份覆寫 `todos.content`（加時間戳行），同交易寫入 `auto_content`、`auto_synced_at`；`none` 也可用（納入舊待辦）。
- 待辦編輯畫面：`stopped` 時顯示「你改過內文，已停止自動更新」＋「恢復自動更新」按鈕（`btn-icon-text`＋`#i-refresh`）；`none` 且連到建議時只顯示「恢復自動更新」按鈕與一行「這張待辦不會自動更新」。按下前確認「會用建議的最新內容覆蓋目前內文」。

## Implementation Contract

- 行為：情境見 spec。
- 驗收：migration 測試（可重跑、CHECK 半設拒絕、刪待辦／刪建議連帶刪除）；repository 測試（compare-and-set 在內容不同時略過、done 略過、NULL 不動、內容未變不寫、搬移連結重設）；以注入方式在讀與寫之間模擬擁有者編輯，不靠重跑；controller 與前端測試。全部用暫存資料庫。
- 範圍外：Non-Goals 所列。

## Risks / Trade-offs

- [擁有者把內文改回與紀錄相同會自動恢復] → 接受，文件註明。
- [跨欄位 CHECK 在 modernc 的支援] → migration 測試涵蓋，不支援則拿掉 CHECK。
