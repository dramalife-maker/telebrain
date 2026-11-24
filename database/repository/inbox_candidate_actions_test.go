package repository

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/inbox"

	"gorm.io/gorm"
	"pkg/rdbms"
	"pkg/taipei"
)

func candidateDatabase(t *testing.T) (context.Context, *gorm.DB, *InboxCandidateRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "inbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, db, NewInboxCandidateRepository(db)
}

var base = time.Date(2026, 11, 22, 14, 0, 0, 0, taipei.Location)

func newCandidate(messageID int64) inbox.NewCandidate {
	title := "工作群"
	return inbox.NewCandidate{ChatID: -100777, ThreadKey: "42", MessageID: messageID, Label: "[工作群] 同事: 請安排", ChatTitle: &title, Text: "請安排簡報"}
}

func save(ctx context.Context, t *testing.T, repository *InboxCandidateRepository, at time.Time, candidates ...inbox.NewCandidate) {
	t.Helper()
	if err := repository.SaveDigest(ctx, inbox.DigestRun{Candidates: candidates, End: at, At: at}); err != nil {
		t.Fatal(err)
	}
}

// Feature: 收件匣候選儲存
//
//	Scenario: digest 寫入的候選再被寫一次時，只更新內容，不改 status、todo_ref、認領與建立時間（go-inbox-candidates: Candidates are persisted before confirmation is sent）
//	  Given 一筆已 captured（含 todo_ref）、一筆 dismissed、一筆被認領的 pending 候選
//	  When 同一批訊息再被 digest 寫入，內容有變
//	  Then 三筆的 status／todo_ref／claimed_at／created_at 不變；label 與 text 更新為新值；updated_at 為這次 digest 的時間
func Test_SaveDigest_UpsertKeepsProcessingState(t *testing.T) {
	ctx, _, repository := candidateDatabase(t)
	save(ctx, t, repository, base, newCandidate(1), newCandidate(2), newCandidate(3))
	first, _ := repository.FindByKey(ctx, -100777, "42", 1)
	second, _ := repository.FindByKey(ctx, -100777, "42", 2)
	third, _ := repository.FindByKey(ctx, -100777, "42", 3)
	claim, claimErr := repository.Claim(ctx, first.ID, base.Add(time.Minute))
	completeErr := repository.Complete(ctx, first.ID, claim, "#7", base.Add(2*time.Minute))
	dismissErr := repository.Dismiss(ctx, second.ID, base.Add(time.Minute))
	liveClaim, liveErr := repository.Claim(ctx, third.ID, base.Add(3*time.Minute))
	changed := newCandidate(1)
	changed.Label, changed.Text = "新短標", "新內容"
	again := []inbox.NewCandidate{changed, newCandidate(2), newCandidate(3)}
	again[1].Label, again[2].Label = "新短標", "新短標"

	save(ctx, t, repository, base.Add(time.Hour), again...)

	afterFirst, _ := repository.Get(ctx, first.ID)
	afterSecond, _ := repository.Get(ctx, second.ID)
	afterThird, _ := repository.Get(ctx, third.ID)
	if claimErr != nil || completeErr != nil || dismissErr != nil || liveErr != nil {
		t.Fatalf("setup: %v %v %v %v", claimErr, completeErr, dismissErr, liveErr)
	}
	if afterFirst.Status != inbox.Captured || afterFirst.TodoRef == nil || *afterFirst.TodoRef != "#7" || afterFirst.Label != "新短標" || afterFirst.Text != "新內容" || !afterFirst.CreatedAt.Equal(first.CreatedAt) || !afterFirst.UpdatedAt.Equal(base.Add(time.Hour)) {
		t.Fatalf("captured candidate changed: %+v", afterFirst)
	}
	if afterSecond.Status != inbox.Dismissed || afterSecond.Label != "新短標" {
		t.Fatalf("dismissed candidate: %+v", afterSecond)
	}
	if afterThird.Status != inbox.Pending || afterThird.ClaimedAt == nil || !afterThird.ClaimedAt.Equal(liveClaim) {
		t.Fatalf("claimed candidate lost its claim: %+v", afterThird)
	}
}

// Feature: 收件匣候選儲存
//
//	Scenario: digest 的候選與 watermark 在同一個交易：寫入失敗時 watermark 不前進、前面的候選也不留（go-inbox-candidates: Candidates are persisted before confirmation is sent）
//	  Given 已有 watermark，與一批第二筆 thread_key 不合法的候選
//	  When 儲存這批 digest
//	  Then 回傳錯誤；第一筆候選沒有留下；watermark 仍是原本的時間
func Test_SaveDigest_IsOneTransaction(t *testing.T) {
	ctx, _, repository := candidateDatabase(t)
	save(ctx, t, repository, base)
	bad := newCandidate(2)
	bad.ThreadKey = "not-a-number"

	err := repository.SaveDigest(ctx, inbox.DigestRun{Candidates: []inbox.NewCandidate{newCandidate(1), bad}, End: base.Add(time.Hour), At: base.Add(time.Hour)})

	pending, _ := repository.ListPending(ctx)
	end, endErr := repository.LastEnd(ctx)
	if err == nil || len(pending) != 0 || endErr != nil || end == nil || !end.Equal(base) {
		t.Fatalf("err %v, pending %d, watermark %v (%v)", err, len(pending), end, endErr)
	}
}

// Feature: 收件匣候選儲存
//
//	Scenario: 認領使 dismiss 被拒（add 進行中），租約 5 分鐘後同一候選可被重新認領，舊認領的完成寫 0 列（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一筆 pending 候選，add 在 T 認領
//	  When T+1 分鐘 dismiss、T+1 分鐘再認領、T+6 分鐘再認領、舊認領在 T+7 分鐘完成、新認領完成
//	  Then dismiss 與再認領回 ErrProcessing；租約過期後再認領成功；舊認領完成回 ErrClaimLost 且候選仍 pending；新認領完成使候選 captured、claimed_at 清空
func Test_Claim_LeaseAndRace(t *testing.T) {
	ctx, _, repository := candidateDatabase(t)
	save(ctx, t, repository, base, newCandidate(1))
	candidate, _ := repository.FindByKey(ctx, -100777, "42", 1)

	first, firstErr := repository.Claim(ctx, candidate.ID, base)
	dismissErr := repository.Dismiss(ctx, candidate.ID, base.Add(time.Minute))
	_, secondErr := repository.Claim(ctx, candidate.ID, base.Add(time.Minute))
	_, atBoundary := repository.Claim(ctx, candidate.ID, base.Add(inbox.ClaimLease))
	renewed, renewErr := repository.Claim(ctx, candidate.ID, base.Add(inbox.ClaimLease+time.Second))
	staleErr := repository.Complete(ctx, candidate.ID, first, "#1", base.Add(7*time.Minute))
	stillPending, _ := repository.Get(ctx, candidate.ID)
	doneErr := repository.Complete(ctx, candidate.ID, renewed, "#2", base.Add(7*time.Minute))
	done, _ := repository.Get(ctx, candidate.ID)

	if firstErr != nil || !errors.Is(dismissErr, inbox.ErrProcessing) || !errors.Is(secondErr, inbox.ErrProcessing) || !errors.Is(atBoundary, inbox.ErrProcessing) || renewErr != nil {
		t.Fatalf("claims: %v, dismiss %v, second %v, boundary %v, renew %v", firstErr, dismissErr, secondErr, atBoundary, renewErr)
	}
	if !errors.Is(staleErr, inbox.ErrClaimLost) || stillPending.Status != inbox.Pending {
		t.Fatalf("stale complete: %v, status %s", staleErr, stillPending.Status)
	}
	if doneErr != nil || done.Status != inbox.Captured || done.TodoRef == nil || *done.TodoRef != "#2" || done.ClaimedAt != nil {
		t.Fatalf("complete: %v %+v", doneErr, done)
	}
}

// Feature: 收件匣候選儲存
//
//	Scenario: 租約過期的候選可以 dismiss；失敗的 add 釋放認領後候選回到可操作狀態；舊認領的釋放不影響新認領（go-inbox-candidates: Candidate actions are claimed）
//	  Given 認領過期的候選；認領後失敗並釋放的候選；被新認領接手的候選
//	  When dismiss、再認領、用舊認領釋放
//	  Then 過期的 dismiss 成功且 claimed_at 清空；釋放後可再認領；舊認領釋放後新認領仍在
func Test_Claim_ReleaseAndExpiredDismiss(t *testing.T) {
	ctx, _, repository := candidateDatabase(t)
	save(ctx, t, repository, base, newCandidate(1), newCandidate(2), newCandidate(3))
	one, _ := repository.FindByKey(ctx, -100777, "42", 1)
	two, _ := repository.FindByKey(ctx, -100777, "42", 2)
	three, _ := repository.FindByKey(ctx, -100777, "42", 3)

	_, _ = repository.Claim(ctx, one.ID, base)
	expiredDismiss := repository.Dismiss(ctx, one.ID, base.Add(6*time.Minute))
	failed, _ := repository.Claim(ctx, two.ID, base)
	releaseErr := repository.Release(ctx, two.ID, failed)
	reclaim, reclaimErr := repository.Claim(ctx, two.ID, base.Add(time.Second))
	old, _ := repository.Claim(ctx, three.ID, base)
	taken, takenErr := repository.Claim(ctx, three.ID, base.Add(6*time.Minute))
	staleRelease := repository.Release(ctx, three.ID, old)

	afterOne, _ := repository.Get(ctx, one.ID)
	afterThree, _ := repository.Get(ctx, three.ID)
	if expiredDismiss != nil || afterOne.Status != inbox.Dismissed || afterOne.ClaimedAt != nil {
		t.Fatalf("expired dismiss: %v %+v", expiredDismiss, afterOne)
	}
	if releaseErr != nil || reclaimErr != nil || reclaim.IsZero() || takenErr != nil || staleRelease != nil || afterThree.ClaimedAt == nil || !afterThree.ClaimedAt.Equal(taken) {
		t.Fatalf("release %v, reclaim %v, taken %v, stale release %v, claim after %+v", releaseErr, reclaimErr, takenErr, staleRelease, afterThree.ClaimedAt)
	}
}

// Feature: 收件匣候選儲存
//
//	Scenario: 動作對不存在、已處理與狀態不符的候選回對應的錯誤（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一筆 captured、一筆 dismissed、一筆 pending 候選
//	  When 對它們 claim、dismiss、restore，並對不存在的 id 操作
//	  Then 已處理的 claim／dismiss 回 ErrAlreadyProcessed；不存在回 ErrCandidateNotFound；restore 非 dismissed 回 ErrNotDismissed，dismissed 的 restore 成功並清掉 todo_ref
func Test_Actions_StateErrors(t *testing.T) {
	ctx, _, repository := candidateDatabase(t)
	save(ctx, t, repository, base, newCandidate(1), newCandidate(2), newCandidate(3))
	captured, _ := repository.FindByKey(ctx, -100777, "42", 1)
	dismissed, _ := repository.FindByKey(ctx, -100777, "42", 2)
	pending, _ := repository.FindByKey(ctx, -100777, "42", 3)
	claim, _ := repository.Claim(ctx, captured.ID, base)
	_ = repository.Complete(ctx, captured.ID, claim, "#1", base)
	_ = repository.Dismiss(ctx, dismissed.ID, base)

	_, claimCaptured := repository.Claim(ctx, captured.ID, base.Add(time.Minute))
	dismissDismissed := repository.Dismiss(ctx, dismissed.ID, base.Add(time.Minute))
	restorePending := repository.Restore(ctx, pending.ID, base.Add(time.Minute))
	restoreCaptured := repository.Restore(ctx, captured.ID, base.Add(time.Minute))
	_, claimMissing := repository.Claim(ctx, 999, base)
	dismissMissing := repository.Dismiss(ctx, 999, base)
	restoreMissing := repository.Restore(ctx, 999, base)
	restoreOK := repository.Restore(ctx, dismissed.ID, base.Add(time.Minute))
	restored, _ := repository.Get(ctx, dismissed.ID)

	if !errors.Is(claimCaptured, inbox.ErrAlreadyProcessed) || !errors.Is(dismissDismissed, inbox.ErrAlreadyProcessed) ||
		!errors.Is(restorePending, inbox.ErrNotDismissed) || !errors.Is(restoreCaptured, inbox.ErrNotDismissed) ||
		!errors.Is(claimMissing, inbox.ErrCandidateNotFound) || !errors.Is(dismissMissing, inbox.ErrCandidateNotFound) || !errors.Is(restoreMissing, inbox.ErrCandidateNotFound) ||
		restoreOK != nil || restored.Status != inbox.Pending || restored.TodoRef != nil {
		t.Fatalf("errors: %v %v %v %v %v %v %v, restore %v %+v", claimCaptured, dismissDismissed, restorePending, restoreCaptured, claimMissing, dismissMissing, restoreMissing, restoreOK, restored)
	}
}

// Feature: 收件匣候選儲存
//
//	Scenario: 清理只刪除早於截止時間的 captured 與 dismissed 候選，pending 不動（go-inbox-candidates: Candidates are persisted before confirmation is sent）
//	  Given 舊的 captured、舊的 dismissed、新的 dismissed、舊的 pending
//	  When 以 summary 保留期的截止時間清理
//	  Then 只刪除舊的 captured 與舊的 dismissed，回報刪除 2 筆
func Test_DeleteProcessedBefore(t *testing.T) {
	ctx, db, repository := candidateDatabase(t)
	old := base.AddDate(0, 0, -90)
	save(ctx, t, repository, old, newCandidate(1), newCandidate(2), newCandidate(3), newCandidate(4))
	ids := map[int64]int64{}
	for messageID := int64(1); messageID <= 4; messageID++ {
		candidate, _ := repository.FindByKey(ctx, -100777, "42", messageID)
		ids[messageID] = candidate.ID
	}
	claim, _ := repository.Claim(ctx, ids[1], old)
	_ = repository.Complete(ctx, ids[1], claim, "#1", old)
	_ = repository.Dismiss(ctx, ids[2], old)
	_ = repository.Dismiss(ctx, ids[3], base)

	removed, err := repository.DeleteProcessedBefore(ctx, base.AddDate(0, 0, -60))

	var left []int64
	if scanErr := db.WithContext(ctx).Raw("SELECT message_id FROM inbox_candidates ORDER BY message_id").Scan(&left).Error; scanErr != nil {
		t.Fatal(scanErr)
	}
	if err != nil || removed != 2 || len(left) != 2 || left[0] != 3 || left[1] != 4 {
		t.Fatalf("removed %d (%v), left %v", removed, err, left)
	}
}

// Feature: 收件匣 digest 狀態
//
//	Scenario: watermark 只匯入一次：第一次匯入成功，之後（包含檔案已改）不再改變；digest 之後以 SaveDigest 推進（go-inbox-candidates: Candidate tables are migrated from Rust data）
//	  Given 還沒有 inbox_digest_state 列
//	  When 匯入 T1、再匯入 T2、讀取、SaveDigest 到 T3、再匯入 T1
//	  Then 第一次回 true、之後回 false；讀到 T1；推進後讀到 T3，再匯入不改它；沒有檔案的匯入（nil）建立空列並同樣只做一次
func Test_DigestState_ImportOnce(t *testing.T) {
	ctx, _, repository := candidateDatabase(t)
	none, noneErr := repository.LastEnd(ctx)
	first, firstErr := repository.ImportOnce(ctx, ptrTime(base))
	second, secondErr := repository.ImportOnce(ctx, ptrTime(base.Add(time.Hour)))
	imported, importedErr := repository.LastEnd(ctx)
	save(ctx, t, repository, base.Add(2*time.Hour))
	third, _ := repository.ImportOnce(ctx, ptrTime(base))
	advanced, _ := repository.LastEnd(ctx)

	if noneErr != nil || none != nil || firstErr != nil || secondErr != nil || !first || second || importedErr != nil || imported == nil || !imported.Equal(base) {
		t.Fatalf("import: %v %v %v %v, read %v", first, second, firstErr, secondErr, imported)
	}
	if third || advanced == nil || !advanced.Equal(base.Add(2*time.Hour)) {
		t.Fatalf("after save: %v %v", third, advanced)
	}

	_, _, emptyRepository := candidateDatabase(t)
	emptyFirst, _ := emptyRepository.ImportOnce(ctx, nil)
	emptySecond, _ := emptyRepository.ImportOnce(ctx, ptrTime(base))
	emptyEnd, _ := emptyRepository.LastEnd(ctx)
	if !emptyFirst || emptySecond || emptyEnd != nil {
		t.Fatalf("empty import: %v %v %v", emptyFirst, emptySecond, emptyEnd)
	}
}

func ptrTime(value time.Time) *time.Time { return &value }
