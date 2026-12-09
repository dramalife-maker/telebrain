## Context

- 狀態：`active` → `done`（完成存 `result_summary`，database/repository/followup.go:128；取消不存，:123）／`abandoned`（次數用完，:118）。
- 交付：`CompleteFollowup.Handle`（application/followup/command/followup.go:153-177）存結果、`PutIfAbsent` 排進對話回覆、呼叫 `notifier.Deliver`；`Brain.drainFollowups`（services/brain/followup.go:46-68）對每筆 pending 結果跑 silentTurn，**成功才**呼叫 `MarkNotified`（followup.go:142，`UPDATE … SET brain_notified = 1 WHERE … status='done' AND brain_notified=0`）；失敗就跳過，下次該 session 的回合開始時再試。
- `PendingNotices`（followup.go:137）：`status='done' AND brain_notified=0 AND result_summary IS NOT NULL`。
- `followup_list`：最多 50 筆，active → abandoned → done（followup.go:88）。

## Decisions

- **取消**：`Cancel` 改為 `DELETE FROM followups WHERE id = ? AND status = 'active'`，回傳是否刪到。
- **完成**：`Complete` 不變（改 `done`＋存結果），因為結果要等交付。
- **交付後刪除**：`MarkNotified` 改為 `DELETE FROM followups WHERE id = ? AND status = 'done' AND brain_notified = 0`（語意改為「交付完成並刪除」，介面名稱可改成 `DeleteDelivered`）。仍只在 `drainFollowups` 的 silentTurn 成功之後呼叫，所以**刪除一定在交付之後**；silentTurn 失敗時不呼叫，該筆保留在 `PendingNotices`，等該 session 下一回合重試。
- 對話裡給使用者看的回覆（`PutIfAbsent`）會被 brain 通知回合（silentTurn）Pop 掉；原本由排程器回合結束後讀 followup 列的 `result_summary` 補送。列刪除後改由 `RunRegistry` 記下 `followup_complete` 的結果、排程器回合後取用，且「列已不存在」視為已結束（實作時補上，契約測試涵蓋）。
- `brain_notified` 欄位保留不刪（不改 schema）。
- **放棄**：擁有者 2026-12-09 決定已放棄的也刪。`AbandonAtLimit` 改為 `DELETE FROM followups WHERE id = ? AND status = 'active' AND attempt_count >= ?`。
- 所有刪除都用單一條件式 DELETE，並以 `RowsAffected` 判斷結果；`MarkNotified` 的 UPDATE 改成刪除，不得留下 `brain_notified=1` 的列；`followup_list` 的排序與 `idx_followups_pending_notify` 隨之檢查。

### 一次性清理 migration（dev:dba 已審）

- 條件（狀態，不看時間）：

  ```sql
  DELETE FROM followups
  WHERE status = 'abandoned'
     OR (status = 'done' AND NOT (brain_notified = 0 AND result_summary IS NOT NULL));
  ```

  - 刪：已放棄的；已完成且結果已交付的（`brain_notified=1`）；舊的取消（`done` 且沒有 `result_summary`）。
  - 留：`active`；已完成、結果還沒交給主對話的（與 `PendingNotices` 條件相同）。
  - `status` 有 CHECK（`active`／`done`／`abandoned`），`brain_notified` 為 `INTEGER NOT NULL`（0／1），沒有 NULL 造成的三值邏輯問題。
- **分批**：不需要（個人用途、表很小），單一 DELETE、單一交易。
- **參照**：沒有其他表以外鍵參照 `followups`；run token 只在記憶體，被刪的 followup 之後若呼叫 `followup_complete` 只會回「不是 active」。
- **回滾**：資料刪除無法以 down migration 還原（專案的 migration 只有 Up）。回滾方式是還原 migrate 在套用前自動寫出的備份 `<db>.bak-<版本>`（`migrate.go` 的 `backupBeforeApplying`，`VACUUM INTO`）。
- **冪等**：重跑時沒有符合的列，影響 0 列。
- **併發**：migration 在啟動時執行；即使與排程器重疊也安全（DELETE 只碰非 active，排程器只認領 active）。實作時確認 `cmd/server` 的啟動順序並寫在 PR。
- **正式環境執行前需擁有者確認**：依 API 唯讀查詢（2026-12-09），目前非 active 的只有 2 筆：
  - #2「委派 CRM 快捷按鈕排序任務」：done、沒有結果（舊的取消）→ **會刪**。
  - #1「rtpcontrol 補獎 DayState 延後更新 - e2e 修正」：done、有結果 → 結果已交付才刪；未交付則保留（API 不回 `brain_notified`，無法事先確認）。
  - 已放棄的目前 0 筆（先前回報的 1 筆是計數錯誤）。
- 驗證一律用暫存資料庫，不得在正式 telebrain.db 上執行；正式環境要等擁有者確認上列 id 後才部署。
## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：
  - repository 測試（暫存 DB）：取消刪除 active、非 active 不動；完成後保留、交付後刪除；交付前不刪。
  - services/brain 測試：silentTurn 成功才刪、失敗保留並於下回合重試成功後刪除。
  - migration 測試（暫存 DB）：active 保留；done＋未交付＋有結果保留；done＋已交付刪；done＋無結果刪；abandoned 刪（即使未通知）；跑兩次無變化；空表不報錯；保留列欄位不變。
  - repository 測試：取消只刪 active；交付後只刪 done 且未通知；放棄只刪次數用完的 active。
  - 契約測試（`GOWORK=off`），followup 相關期望更新。