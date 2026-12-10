package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/followup"

	"pkg/rdbms"
)

func newFollowupFixture(t *testing.T) (context.Context, *FollowupRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "followup.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, NewFollowupRepository(db)
}

func followupDraft(title, next string) followup.Draft {
	return followup.Draft{Title: title, Prompt: "查 " + title, ChatID: -1002346896729, AgentType: "fake", NextRun: at(next), IntervalSeconds: 60}
}

// Feature: 交辦追蹤儲存
//
//	Scenario: 寫入的欄位完整讀回，新追蹤是 active、未嘗試、未通知，時間以 +08:00 儲存（go-heartbeat-followups: Followup parity）
//	  Given 一筆帶 thread、專案欄位空白與 model 的追蹤
//	  When 寫入並讀回
//	  Then 欄位相同；status active、attempt_count 0、brain_notified false；資料庫裡的 next_run 是帶 +08:00 的文字；不存在的 id 回 nil
func Test_FollowupRepository_AddAndGet(t *testing.T) {
	ctx, repository := newFollowupFixture(t)
	thread, model := int64(1348), "opus"
	draft := followupDraft("CI", "2026-08-03 01:00")
	draft.ThreadID, draft.AgentModel = &thread, &model

	id, err := repository.Add(ctx, draft, at("2026-08-01 00:00"))
	got, getErr := repository.Get(ctx, id)
	missing, missingErr := repository.Get(ctx, 999)

	var stored string
	if scanErr := repository.db.WithContext(ctx).Raw("SELECT next_run FROM followups WHERE id = ?", id).Scan(&stored).Error; scanErr != nil {
		t.Fatal(scanErr)
	}
	if err != nil || getErr != nil || missingErr != nil || missing != nil || got == nil {
		t.Fatalf("add %v, get %v %v, missing %v %v", err, got, getErr, missing, missingErr)
	}
	if got.Title != "CI" || got.Prompt != "查 CI" || got.ChatID != -1002346896729 || *got.ThreadID != 1348 || *got.AgentModel != "opus" ||
		got.IntervalSeconds != 60 || got.AttemptCount != 0 || got.Status != "active" || got.BrainNotified || got.ResultSummary != nil || !got.NextRun.Equal(at("2026-08-03 01:00")) {
		t.Fatalf("followup = %+v", got)
	}
	if stored != "2026-08-03 09:00:00+08:00" {
		t.Fatalf("stored next_run = %q", stored)
	}
}

// Feature: daily-planning（Active agent work API）
//
//	Scenario: 依狀態列出；active 依 next_run、其餘由新到舊
//	  Given 兩筆 active、兩筆 done（都有結果）、一筆 abandoned（以 SQL 寫入的舊資料）
//	  When 依 done、active、abandoned 列出
//	  Then done 只含兩筆 done 且新的在前；active 只含 active 且 next_run 早的在前、abandoned 只含一筆；limit 生效
func Test_FollowupRepository_ListByStatus(t *testing.T) {
	ctx, repository := newFollowupFixture(t)
	laterID, _ := repository.Add(ctx, followupDraft("later", "2026-08-02 01:00"), at("2026-08-01 00:00"))
	soonID, _ := repository.Add(ctx, followupDraft("soon", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	firstDone, _ := repository.Add(ctx, followupDraft("first-done", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	secondDone, _ := repository.Add(ctx, followupDraft("second-done", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	gone, _ := repository.Add(ctx, followupDraft("gone", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	if _, err := repository.Complete(ctx, firstDone, "ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Complete(ctx, secondDone, "ok2"); err != nil {
		t.Fatal(err)
	}
	if err := repository.db.WithContext(ctx).Exec("UPDATE followups SET status = 'abandoned' WHERE id = ?", gone).Error; err != nil {
		t.Fatal(err)
	}

	done, doneErr := repository.ListByStatus(ctx, followup.StatusDone, 10)
	active, activeErr := repository.ListByStatus(ctx, followup.StatusActive, 10)
	abandoned, abandonedErr := repository.ListByStatus(ctx, followup.StatusAbandoned, 10)
	limited, limitedErr := repository.ListByStatus(ctx, followup.StatusDone, 1)

	if doneErr != nil || activeErr != nil || abandonedErr != nil || limitedErr != nil {
		t.Fatalf("errors %v %v %v %v", doneErr, activeErr, abandonedErr, limitedErr)
	}
	if len(done) != 2 || done[0].ID != secondDone || done[1].ID != firstDone || done[1].ResultSummary == nil || *done[1].ResultSummary != "ok" {
		t.Fatalf("done %+v", done)
	}
	if len(active) != 2 || active[0].ID != soonID || active[1].ID != laterID {
		t.Fatalf("active %+v", active)
	}
	if len(abandoned) != 1 || abandoned[0].ID != gone || len(limited) != 1 || limited[0].ID != secondDone {
		t.Fatalf("abandoned %+v, limited %+v", abandoned, limited)
	}
}

// Feature: 交辦追蹤儲存
//
//	Scenario: 到期只含 active 且 next_run 不晚於現在的追蹤；被外部工具強制成 Unix epoch 的也讀得到（go-heartbeat-followups: Followup parity）
//	  Given 現在 2026-08-01 01:10 UTC：到期的、未到期的、已完成的、被寫成 1970-01-01 08:00:00+08:00 的各一筆
//	  When 查到期
//	  Then 依 id 回到期的與 1970 那筆，1970 那筆的時間是 UTC 的 Unix epoch
func Test_FollowupRepository_Due(t *testing.T) {
	ctx, repository := newFollowupFixture(t)
	due, _ := repository.Add(ctx, followupDraft("due", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	_, _ = repository.Add(ctx, followupDraft("later", "2026-08-02 01:00"), at("2026-08-01 00:00"))
	finished, _ := repository.Add(ctx, followupDraft("finished", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	forced, _ := repository.Add(ctx, followupDraft("forced", "2099-01-01 00:00"), at("2026-08-01 00:00"))
	if _, err := repository.Cancel(ctx, finished); err != nil {
		t.Fatal(err)
	}
	if err := repository.db.WithContext(ctx).Exec("UPDATE followups SET next_run = '1970-01-01 08:00:00+08:00' WHERE id = ?", forced).Error; err != nil {
		t.Fatal(err)
	}

	rows, err := repository.Due(ctx, at("2026-08-01 01:10"))

	if err != nil || len(rows) != 2 || rows[0].ID != due || rows[1].ID != forced || !rows[1].NextRun.Equal(time.Unix(0, 0)) {
		t.Fatalf("due %+v, %v", rows, err)
	}
}

// Feature: 交辦追蹤儲存
//
//	Scenario: 認領是條件式更新：只有看到相同 next_run 的第一個呼叫者拿到，次數加一並移到下次；沒認領到的回 nil（go-heartbeat-followups: Followup parity）
//	  Given 一筆 next_run 為 01:00 的追蹤
//	  When 兩個呼叫者都以 01:00 認領，之後再以過期的 01:00 認領一次，最後以 epoch 強制到期的追蹤用 epoch 認領
//	  Then 第一個拿到 attempt_count 1 與新的 next_run；第二個與過期的回 nil；epoch 那筆可被認領
func Test_FollowupRepository_ClaimOnce(t *testing.T) {
	ctx, repository := newFollowupFixture(t)
	id, _ := repository.Add(ctx, followupDraft("CI", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	forced, _ := repository.Add(ctx, followupDraft("forced", "2099-01-01 00:00"), at("2026-08-01 00:00"))
	if err := repository.db.WithContext(ctx).Exec("UPDATE followups SET next_run = '1970-01-01 08:00:00+08:00' WHERE id = ?", forced).Error; err != nil {
		t.Fatal(err)
	}

	first, firstErr := repository.Claim(ctx, id, at("2026-08-01 01:00"), at("2026-08-01 01:11"))
	second, secondErr := repository.Claim(ctx, id, at("2026-08-01 01:00"), at("2026-08-01 01:12"))
	stale, staleErr := repository.Claim(ctx, id, at("2026-08-01 01:00"), at("2026-08-01 01:13"))
	epoch, epochErr := repository.Claim(ctx, forced, time.Unix(0, 0), at("2026-08-01 01:14"))

	if firstErr != nil || secondErr != nil || staleErr != nil || epochErr != nil {
		t.Fatalf("errors %v %v %v %v", firstErr, secondErr, staleErr, epochErr)
	}
	if first == nil || first.AttemptCount != 1 || !first.NextRun.Equal(at("2026-08-01 01:11")) || second != nil || stale != nil {
		t.Fatalf("first %+v, second %v, stale %v", first, second, stale)
	}
	if epoch == nil || epoch.AttemptCount != 1 || !epoch.NextRun.Equal(at("2026-08-01 01:14")) {
		t.Fatalf("epoch = %+v", epoch)
	}
}

// Feature: 交辦追蹤儲存
//
//	Scenario: 完成留下結果等交付；取消、放棄與交付後刪除，都只作用在符合條件的列（go-heartbeat-followups: Followup parity）
//	  Given 四筆 active 追蹤，其中一筆已用到 24 次
//	  When 完成第一筆（兩次）、取消第二筆（兩次）、對第三筆與用滿的第四筆放棄、再交付第一筆（兩次）
//	  Then 完成後第一筆仍在、是 done 並在待通知清單；取消與放棄用滿的列被刪除，取消不存在的與完成已取消的回 nil／false，未用滿的不放棄；交付第一筆刪除它，再交付回 false
//
// spectra-scenario: async-mcp-followup / followup_cancel stops further runs
func Test_FollowupRepository_Lifecycle(t *testing.T) {
	ctx, repository := newFollowupFixture(t)
	var ids []int64
	for _, title := range []string{"a", "b", "c", "d"} {
		id, _ := repository.Add(ctx, followupDraft(title, "2026-08-01 01:00"), at("2026-08-01 00:00"))
		ids = append(ids, id)
	}
	if err := repository.db.WithContext(ctx).Exec("UPDATE followups SET attempt_count = ? WHERE id = ?", followup.MaxAttempts, ids[3]).Error; err != nil {
		t.Fatal(err)
	}

	done, _ := repository.Complete(ctx, ids[0], "好了")
	again, _ := repository.Complete(ctx, ids[0], "又好了")
	completed, _ := repository.Get(ctx, ids[0])
	pending, _ := repository.PendingNotices(ctx)
	cancelled, _ := repository.Cancel(ctx, ids[1])
	cancelledAgain, _ := repository.Cancel(ctx, ids[1])
	completeCancelled, _ := repository.Complete(ctx, ids[1], "x")
	cancelledRow, _ := repository.Get(ctx, ids[1])
	earlyAbandon, _ := repository.AbandonAtLimit(ctx, ids[2])
	early, _ := repository.Get(ctx, ids[2])
	abandoned, _ := repository.AbandonAtLimit(ctx, ids[3])
	abandonedRow, _ := repository.Get(ctx, ids[3])
	marked, _ := repository.MarkNotified(ctx, ids[0])
	markedAgain, _ := repository.MarkNotified(ctx, ids[0])
	afterMark, _ := repository.PendingNotices(ctx)
	deliveredRow, _ := repository.Get(ctx, ids[0])

	if done == nil || done.Status != "done" || *done.ResultSummary != "好了" || done.BrainNotified || again != nil {
		t.Fatalf("done %+v, again %v", done, again)
	}
	if completed == nil || completed.Status != "done" || len(pending) != 1 || pending[0].ID != ids[0] {
		t.Fatalf("completed %+v, pending %+v: a completed followup waits for its delivery", completed, pending)
	}
	if !cancelled || cancelledAgain || completeCancelled != nil || cancelledRow != nil {
		t.Fatalf("cancel %v %v, complete %v, row %+v", cancelled, cancelledAgain, completeCancelled, cancelledRow)
	}
	if earlyAbandon || early == nil || !abandoned || abandonedRow != nil {
		t.Fatalf("early abandon %v (%+v), abandon %v (%+v)", earlyAbandon, early, abandoned, abandonedRow)
	}
	if !marked || markedAgain || len(afterMark) != 0 || deliveredRow != nil {
		t.Fatalf("delivered %v %v, after %+v, row %+v", marked, markedAgain, afterMark, deliveredRow)
	}
}

// Feature: 交辦追蹤儲存
//
//	Scenario: 取消只刪 active；交付後刪除只刪 done 且未通知的列（go-heartbeat-followups: Followup parity）
//	  Given 一筆 active、一筆已完成待交付、一筆已完成且 brain_notified 為 1 的舊資料
//	  When 取消已完成的、交付 active 的、交付 brain_notified 為 1 的
//	  Then 三者都回 false 且三列都還在
func Test_FollowupRepository_DeletesOnlyWhatTheConditionNames(t *testing.T) {
	ctx, repository := newFollowupFixture(t)
	active, _ := repository.Add(ctx, followupDraft("active", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	waiting, _ := repository.Add(ctx, followupDraft("waiting", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	legacy, _ := repository.Add(ctx, followupDraft("legacy", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	for _, id := range []int64{waiting, legacy} {
		if _, err := repository.Complete(ctx, id, "ok"); err != nil {
			t.Fatal(err)
		}
	}
	if err := repository.db.WithContext(ctx).Exec("UPDATE followups SET brain_notified = 1 WHERE id = ?", legacy).Error; err != nil {
		t.Fatal(err)
	}

	cancelDone, _ := repository.Cancel(ctx, waiting)
	deliverActive, _ := repository.MarkNotified(ctx, active)
	deliverLegacy, _ := repository.MarkNotified(ctx, legacy)

	var remaining int64
	if err := repository.db.WithContext(ctx).Raw("SELECT count(*) FROM followups").Scan(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	if cancelDone || deliverActive || deliverLegacy || remaining != 3 {
		t.Fatalf("cancel done %v, deliver active %v, deliver legacy %v, %d rows left", cancelDone, deliverActive, deliverLegacy, remaining)
	}
}

// Feature: 交辦追蹤儲存
//
//	Scenario: 來源建議隨追蹤寫入與讀回（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 一張建議、一筆帶它的追蹤與一筆沒有來源的追蹤
//	  When 讀回
//	  Then 前者的 AdviceID 是那張建議，後者是 nil
//
// spectra-scenario: async-mcp-followup / Result returns to the advice discussion
func Test_FollowupRepository_KeepsTheAdvice(t *testing.T) {
	ctx, repository := newFollowupFixture(t)
	if err := repository.db.Exec(`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id) VALUES (17, -100, 's', 1)`).Error; err != nil {
		t.Fatal(err)
	}
	advice := int64(17)
	linked := followupDraft("建議", "2026-08-03 01:00")
	linked.AdviceID = &advice

	linkedID, err := repository.Add(ctx, linked, at("2026-08-01 00:00"))
	plainID, plainErr := repository.Add(ctx, followupDraft("一般", "2026-08-03 01:00"), at("2026-08-01 00:00"))
	got, _ := repository.Get(ctx, linkedID)
	plain, _ := repository.Get(ctx, plainID)

	if err != nil || plainErr != nil || got == nil || got.AdviceID == nil || *got.AdviceID != 17 || plain == nil || plain.AdviceID != nil {
		t.Fatalf("linked %+v (%v), plain %+v (%v)", got, err, plain, plainErr)
	}
}
