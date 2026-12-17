package repository

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/inbox"

	"pkg/rdbms"
	"pkg/taipei"

	"gorm.io/gorm"
)

var adviceNow = time.Date(2026, 11, 22, 12, 0, 0, 0, taipei.Location)

func adviceDatabase(t *testing.T) (context.Context, *gorm.DB, *InboxAdviceRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "advice.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, db, NewInboxAdviceRepository(db)
}

func newBatch(messages ...int64) inbox.NewAdviceBatch {
	batch := inbox.NewAdviceBatch{SourceChatID: -100, SourceThreadKey: "42", InputSnapshot: "snapshot", HomeChatID: 1001, SnapshotMaxMessageID: 10}
	for _, message := range messages {
		batch.Sources = append(batch.Sources, inbox.SourceRef{ChatID: -100, ThreadKey: "42", MessageID: message})
	}
	return batch
}

// readyBatch creates a batch and takes it through analysis to ready.
func readyBatch(ctx context.Context, t *testing.T, repository *InboxAdviceRepository, message int64) int64 {
	t.Helper()
	id, created, err := repository.CreateBatch(ctx, newBatch(message), adviceNow)
	if err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	reserved, err := repository.ReserveAnalysis(ctx, id, adviceNow, 3, 10*time.Minute)
	if err != nil || !reserved {
		t.Fatalf("reserve analysis: %v %v", reserved, err)
	}
	if ok, err := repository.RecordSuccess(ctx, id, `{"decision":"suggest","summary":"s"}`, adviceNow); err != nil || !ok {
		t.Fatalf("record success: %v %v", ok, err)
	}
	return id
}

// sentBatch takes a ready batch through delivery.
func sentBatch(ctx context.Context, t *testing.T, repository *InboxAdviceRepository, message, sentMessage int64) int64 {
	t.Helper()
	id := readyBatch(ctx, t, repository, message)
	if reserved, err := repository.ReserveDelivery(ctx, id, adviceNow, 3, 10*time.Minute); err != nil || !reserved {
		t.Fatalf("reserve delivery: %v %v", reserved, err)
	}
	if ok, err := repository.RecordDeliverySuccess(ctx, id, sentMessage, nil, adviceNow); err != nil || !ok {
		t.Fatalf("record delivery: %v %v", ok, err)
	}
	return id
}

func statusOf(ctx context.Context, t *testing.T, repository *InboxAdviceRepository, id int64) inbox.AdviceBatch {
	t.Helper()
	batch, err := repository.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 分析進行中批次被過期，分析結果寫回 0 列，批次維持 expired 且沒有結果（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個已預約分析的 pending_analysis 批次，其後被過期規則標為 expired
//	  When 分析結果、略過與失敗依序寫回
//	  Then 三者都回報沒有寫入；批次仍是 expired，result_json 為空
func Test_InboxAdviceRepository_AnalysisInProgressThenExpired(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	id, _, _ := repository.CreateBatch(ctx, newBatch(1), adviceNow.Add(-25*time.Hour))
	if reserved, err := repository.ReserveAnalysis(ctx, id, adviceNow, 3, 10*time.Minute); err != nil || !reserved {
		t.Fatalf("reserve: %v %v", reserved, err)
	}
	rule := inbox.AdviceExpiry{CreatedBefore: adviceNow.Add(-24 * time.Hour), HomeChatID: 1001, WhitelistedChats: []int64{-100}}
	expired, err := repository.ExpireStale(ctx, rule, adviceNow)
	if err != nil || expired != 1 {
		t.Fatalf("expire: %d %v", expired, err)
	}

	success, errSuccess := repository.RecordSuccess(ctx, id, `{"decision":"suggest","summary":"s"}`, adviceNow)
	skip, errSkip := repository.RecordSkip(ctx, id, adviceNow)
	failure, errFailure := repository.RecordAnalysisFailure(ctx, id, "late", 3, adviceNow)

	got := statusOf(ctx, t, repository, id)
	if success || skip || failure || errSuccess != nil || errSkip != nil || errFailure != nil {
		t.Fatalf("late writes changed the batch: %v %v %v", success, skip, failure)
	}
	if got.Status != inbox.AdviceExpired || got.ResultJSON != nil || got.LastError == nil || *got.LastError != "created over 24 hours ago without delivery" {
		t.Fatalf("batch = %+v", got)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 送達後的過期與失敗寫入不覆蓋 sent；送達時剛好被過期的批次仍記為 sent（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個 sent 批次與一個送出訊息時被過期的 ready 批次
//	  When 對 sent 批次過期與記錄送達失敗；對過期批次記錄送達成功
//	  Then sent 批次不變；過期批次成為 sent，帶有訊息 id
func Test_InboxAdviceRepository_DeliveryOutcomeAgainstExpiry(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	sent := sentBatch(ctx, t, repository, 1, 900)
	racing := readyBatch(ctx, t, repository, 2)
	if reserved, _ := repository.ReserveDelivery(ctx, racing, adviceNow, 3, 10*time.Minute); !reserved {
		t.Fatal("reserve delivery")
	}
	if expired, err := repository.Expire(ctx, racing, "home destination changed", adviceNow); err != nil || !expired {
		t.Fatalf("expire racing: %v %v", expired, err)
	}

	expireSent, _ := repository.Expire(ctx, sent, "late", adviceNow)
	failSent, _ := repository.RecordDeliveryFailure(ctx, sent, "late", 3, adviceNow)
	delivered, err := repository.RecordDeliverySuccess(ctx, racing, 901, nil, adviceNow)

	if expireSent || failSent || !delivered || err != nil {
		t.Fatalf("expire sent %v, fail sent %v, delivered %v, %v", expireSent, failSent, delivered, err)
	}
	if got := statusOf(ctx, t, repository, sent); got.Status != inbox.AdviceSent || got.LastError != nil {
		t.Fatalf("sent batch = %+v", got)
	}
	got := statusOf(ctx, t, repository, racing)
	if got.Status != inbox.AdviceSent || got.SentMessageID == nil || *got.SentMessageID != 901 || got.LastError != nil {
		t.Fatalf("racing batch = %+v", got)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 略過與結案不會同時成立，已結案或已略過的建議不接受另一個動作（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個已略過與一個已結案的 sent 建議
//	  When 對前者結案、對後者略過與復原
//	  Then 結案寫入回報 false；略過與復原回 ErrAdviceInvalidState；資料庫的 CHECK 也拒絕兩者並存
func Test_InboxAdviceRepository_DismissAndResolveNeverBoth(t *testing.T) {
	ctx, db, repository := adviceDatabase(t)
	dismissed := sentBatch(ctx, t, repository, 1, 900)
	resolved := sentBatch(ctx, t, repository, 2, 901)
	if err := repository.Dismiss(ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	if ok, err := repository.CommitReevalResolved(ctx, resolved, inbox.AdviceState{}, adviceNow, 20, nil); err != nil || !ok {
		t.Fatalf("resolve: %v %v", ok, err)
	}

	resolveDismissed, _ := repository.CommitReevalResolved(ctx, dismissed, inbox.AdviceState{}, adviceNow, 21, nil)
	dismissResolved := repository.Dismiss(ctx, resolved, nil, adviceNow)
	restoreResolved := repository.Restore(ctx, resolved, adviceNow)
	missing := repository.Dismiss(ctx, 999, nil, adviceNow)

	if resolveDismissed || !errors.Is(dismissResolved, inbox.ErrAdviceInvalidState) || !errors.Is(restoreResolved, inbox.ErrAdviceInvalidState) || !errors.Is(missing, inbox.ErrAdviceNotFound) {
		t.Fatalf("resolve dismissed %v, dismiss resolved %v, restore resolved %v, missing %v", resolveDismissed, dismissResolved, restoreResolved, missing)
	}
	if got := statusOf(ctx, t, repository, dismissed); got.ResolvedAt != nil || got.DismissedAt == nil {
		t.Fatalf("dismissed = %+v", got)
	}
	both := db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET dismissed_at = ? WHERE id = ?`, stamp(adviceNow), resolved).Error
	if both == nil {
		t.Fatal("the table accepted dismissed_at together with resolved_at")
	}
	if err := repository.Restore(ctx, dismissed, adviceNow); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(ctx, t, repository, dismissed); got.DismissedAt != nil || !got.Open() {
		t.Fatalf("restored = %+v", got)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 同一則來源訊息只屬於一個批次，重複建立不留下半個批次（go-inbox-advice: Advice state writes are conditional）
//	  Given 批次 A 持有訊息 1 與 2
//	  When 建立持有訊息 2 與 3 的批次 B
//	  Then B 回報未建立；批次表只有 A；訊息 3 沒有被 B 持有，仍可由新批次取得
func Test_InboxAdviceRepository_BatchHasOneOwner(t *testing.T) {
	ctx, db, repository := adviceDatabase(t)
	owner, created, err := repository.CreateBatch(ctx, newBatch(1, 2), adviceNow)
	if err != nil || !created {
		t.Fatalf("first: %v %v", created, err)
	}

	_, second, err := repository.CreateBatch(ctx, newBatch(3, 2), adviceNow)

	var batches int64
	db.WithContext(ctx).Raw(`SELECT count(*) FROM inbox_advice_batches`).Scan(&batches)
	assigned, _ := repository.AssignedMessageIDs(ctx, -100, "42")
	if err != nil || second || batches != 1 || !reflect.DeepEqual(assigned, map[int64]struct{}{1: {}, 2: {}}) {
		t.Fatalf("second created %v, batches %d, assigned %v, %v", second, batches, assigned, err)
	}
	if _, third, err := repository.CreateBatch(ctx, newBatch(3), adviceNow); err != nil || !third {
		t.Fatalf("third: %v %v", third, err)
	}
	if owned, _, _ := repository.LatestOwnedInbound(ctx, owner); owned.MessageID != 2 {
		t.Fatalf("latest owned = %+v", owned)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 分析與送達的嘗試次數用完後批次變成 failed，預約之間依注入時鐘等待（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個 pending_analysis 批次，上限 3 次、重試間隔 10 分鐘
//	  When 在同一時刻連續預約，再每隔 10 分鐘預約並記錄失敗
//	  Then 同一時刻只有第一次成功；第 3 次失敗後批次為 failed，第 4 次預約不再成功
func Test_InboxAdviceRepository_AnalysisAttemptsExhaust(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	id, _, _ := repository.CreateBatch(ctx, newBatch(1), adviceNow)
	delay := 10 * time.Minute

	first, _ := repository.ReserveAnalysis(ctx, id, adviceNow, 3, delay)
	again, _ := repository.ReserveAnalysis(ctx, id, adviceNow, 3, delay)
	if !first || again {
		t.Fatalf("first %v, again %v", first, again)
	}
	var statuses []inbox.AdviceStatus
	for step := 0; step < 3; step++ {
		at := adviceNow.Add(time.Duration(step) * delay)
		if step > 0 {
			if reserved, _ := repository.ReserveAnalysis(ctx, id, at, 3, delay); !reserved {
				t.Fatalf("step %d: not reserved", step)
			}
		}
		if ok, err := repository.RecordAnalysisFailure(ctx, id, "boom", 3, at); err != nil || !ok {
			t.Fatalf("failure: %v %v", ok, err)
		}
		statuses = append(statuses, statusOf(ctx, t, repository, id).Status)
	}
	after, _ := repository.ReserveAnalysis(ctx, id, adviceNow.Add(time.Hour), 3, delay)

	if !reflect.DeepEqual(statuses, []inbox.AdviceStatus{inbox.AdvicePendingAnalysis, inbox.AdvicePendingAnalysis, inbox.AdviceFailed}) || after {
		t.Fatalf("statuses %v, reserved after failure %v", statuses, after)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 過期規則依建立時間、主場與白名單過期未送出的批次，已送出的不受影響（go-inbox-advice: Advice state writes are conditional）
//	  Given 四個批次：逾 24 小時、主場不同、來源不在白名單、正常，另有一個 sent 批次
//	  When 以目前主場與白名單執行一次過期
//	  Then 前三個各帶對應原因成為 expired；正常批次與 sent 批次不變
func Test_InboxAdviceRepository_ExpireStaleReasons(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	old, _, _ := repository.CreateBatch(ctx, newBatch(1), adviceNow.Add(-25*time.Hour))
	moved := newBatch(2)
	moved.HomeChatID = 2002
	movedID, _, _ := repository.CreateBatch(ctx, moved, adviceNow)
	removed := newBatch(3)
	removed.SourceChatID = -200
	removed.Sources = []inbox.SourceRef{{ChatID: -200, ThreadKey: "42", MessageID: 3}}
	removedID, _, _ := repository.CreateBatch(ctx, removed, adviceNow)
	fresh, _, _ := repository.CreateBatch(ctx, newBatch(4), adviceNow)
	sent := sentBatch(ctx, t, repository, 5, 900)

	rule := inbox.AdviceExpiry{CreatedBefore: adviceNow.Add(-24 * time.Hour), HomeChatID: 1001, WhitelistedChats: []int64{-100}}
	count, err := repository.ExpireStale(ctx, rule, adviceNow)

	reasons := map[int64]string{old: "created over 24 hours ago without delivery", movedID: "home destination changed", removedID: "source chat removed from whitelist"}
	for id, reason := range reasons {
		if got := statusOf(ctx, t, repository, id); got.Status != inbox.AdviceExpired || got.LastError == nil || *got.LastError != reason {
			t.Fatalf("batch %d = %+v, want %q", id, got, reason)
		}
	}
	if count != 3 || err != nil || statusOf(ctx, t, repository, fresh).Status != inbox.AdvicePendingAnalysis || statusOf(ctx, t, repository, sent).Status != inbox.AdviceSent {
		t.Fatalf("expired %d, %v", count, err)
	}
	if none, err := repository.ExpireStale(ctx, inbox.AdviceExpiry{CreatedBefore: adviceNow.Add(-24 * time.Hour), HomeChatID: 1001}, adviceNow); err != nil || none != 1 {
		t.Fatalf("empty whitelist expires the remaining batch: %d %v", none, err)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 群組重新評估整筆原子提交：任一成員已略過時沒有任何成員被改寫（go-inbox-advice: Advice state writes are conditional）
//	  Given 同一話題的兩個 sent 建議，第二個已略過
//	  When 提交更新第一個、推進兩者水位的群組結果
//	  Then 提交回報 false；第一個建議的結果與水位不變
func Test_InboxAdviceRepository_GroupCommitIsAtomic(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	first := sentBatch(ctx, t, repository, 1, 900)
	second := sentBatch(ctx, t, repository, 2, 901)
	if err := repository.Dismiss(ctx, second, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	before := statusOf(ctx, t, repository, first)

	_, committed, err := repository.CommitGroupReeval(ctx, inbox.GroupCommit{
		MemberIDs: []int64{first, second}, Watermark: 50,
		Updates: []inbox.GroupMemberUpdate{{AdviceID: first, ResultJSON: `{"decision":"suggest","summary":"new"}`}},
	}, adviceNow)

	after := statusOf(ctx, t, repository, first)
	if committed || err != nil || !reflect.DeepEqual(before.ResultJSON, after.ResultJSON) || !reflect.DeepEqual(before.ReevalWatermark, after.ReevalWatermark) {
		t.Fatalf("committed %v, %v; before %+v after %+v", committed, err, before, after)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 群組重新評估把指派的 inbound 記為該建議的來源，沒有指派的 inbound 開新批次（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個 sent 建議
//	  When 提交指派訊息 7 給它、並以訊息 8 開新批次的群組結果
//	  Then 該建議持有訊息 7；新批次是 pending_analysis 且持有訊息 8；水位推進到 8
func Test_InboxAdviceRepository_GroupCommitAssignsAndOpensBatch(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	member := sentBatch(ctx, t, repository, 1, 900)
	newBatchSources := newBatch(8)

	_, committed, err := repository.CommitGroupReeval(ctx, inbox.GroupCommit{
		MemberIDs: []int64{member}, Watermark: 8,
		Assignments: []inbox.GroupAssignment{{MessageID: 7, AdviceID: &member}, {MessageID: 8}},
		NewBatch:    &newBatchSources,
	}, adviceNow)

	assigned, _ := repository.AssignedMessageIDs(ctx, -100, "42")
	owned, _, _ := repository.LatestOwnedInbound(ctx, member)
	got := statusOf(ctx, t, repository, member)
	if !committed || err != nil || owned.MessageID != 7 || len(assigned) != 3 || got.ReevalWatermark == nil || *got.ReevalWatermark != 8 {
		t.Fatalf("committed %v, %v; owned %+v; assigned %v; batch %+v", committed, err, owned, assigned, got)
	}
	due, _ := repository.LoadDueAnalysis(ctx, adviceNow, 5)
	if len(due) != 1 || due[0].Status != inbox.AdvicePendingAnalysis {
		t.Fatalf("due = %+v", due)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 加入待辦只對開啟中且還沒有待辦的建議，且只連一次
//	  Given 一個 sent 建議、一個已結案的建議與三個待辦
//	  When 待辦一連到開啟的建議，再連待辦二；待辦三連到已結案的建議
//	  Then 第一次成功、其餘回報 false；建議只連著待辦一，todo_ref 也是它；已結案的建議沒有連結
func Test_InboxAdviceRepository_TodoLinkedOnce(t *testing.T) {
	ctx, db, repository := adviceDatabase(t)
	open := sentBatch(ctx, t, repository, 1, 900)
	closed := sentBatch(ctx, t, repository, 2, 901)
	_, _ = repository.CommitReevalResolved(ctx, closed, inbox.AdviceState{}, adviceNow, 9, nil)
	_, one := realTodo(ctx, t, db)
	_, two := realTodo(ctx, t, db)
	_, three := realTodo(ctx, t, db)

	first, _ := repository.SetTodoRef(ctx, open, "#"+one, "", adviceNow)
	second, _ := repository.SetTodoRef(ctx, open, two, "", adviceNow)
	onClosed, _ := repository.SetTodoRef(ctx, closed, three, "", adviceNow)

	got := statusOf(ctx, t, repository, open)
	if !first || second || onClosed || got.TodoRef == nil || *got.TodoRef != one || !slices.Equal(got.TodoIDs, []int64{1}) || statusOf(ctx, t, repository, closed).HasTodo() {
		t.Fatalf("first %v, second %v, closed %v, advice %+v", first, second, onClosed, got)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 由待辦找回連到它的建議（coordinator-read-tools: Coordinator can read one todo in full）
//	  Given 一張建議連著待辦一，待辦二沒有建議
//	  When 分別以兩個待辦查建議
//	  Then 待辦一得到那張建議的編號，待辦二是空的
//
// spectra-scenario: coordinator-read-tools / Todo with content, params and linked advice
func Test_InboxAdviceRepository_AdviceIDsOfTodo(t *testing.T) {
	ctx, db, repository := adviceDatabase(t)
	sentBatch(ctx, t, repository, 1, 900)
	linked := sentBatch(ctx, t, repository, 2, 901)
	_, one := realTodo(ctx, t, db)
	realTodo(ctx, t, db)
	if ok, err := repository.SetTodoRef(ctx, linked, one, "", adviceNow); err != nil || !ok {
		t.Fatalf("link: %v %v", ok, err)
	}

	of, err := repository.AdviceIDsOfTodo(ctx, 1)
	none, noneErr := repository.AdviceIDsOfTodo(ctx, 2)

	if err != nil || noneErr != nil || !slices.Equal(of, []int64{linked}) || len(none) != 0 {
		t.Fatalf("of todo 1 = %v (%v), of todo 2 = %v (%v)", of, err, none, noneErr)
	}
}

// Feature: 主動建議狀態寫入
//
//	Scenario: 啟動時釋放前一個行程留下的預約：分析與送達的預約立即到期，嘗試次數保留；有退避的失敗與其他批次不動（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個分析已預約、一個送達已預約、一個分析失敗後退避中的批次，一個剛建立的批次
//	  When 釋放預約
//	  Then 回報釋放 2 列；前兩個批次立即到期且嘗試次數仍為 1；退避中的批次維持原本的下次時間；剛建立的批次不動
func Test_InboxAdviceRepository_ReleaseReservations(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	delay := 10 * time.Minute
	analyzing, _, _ := repository.CreateBatch(ctx, newBatch(1), adviceNow)
	_, _ = repository.ReserveAnalysis(ctx, analyzing, adviceNow, 3, delay)
	delivering := readyBatch(ctx, t, repository, 2)
	_, _ = repository.ReserveDelivery(ctx, delivering, adviceNow, 3, delay)
	backoff, _, _ := repository.CreateBatch(ctx, newBatch(3), adviceNow)
	_, _ = repository.ReserveAnalysis(ctx, backoff, adviceNow, 3, delay)
	_, _ = repository.RecordAnalysisFailure(ctx, backoff, "boom", 3, adviceNow)
	fresh, _, _ := repository.CreateBatch(ctx, newBatch(4), adviceNow)
	later := adviceNow.Add(time.Minute)

	released, err := repository.ReleaseReservations(ctx, later)

	first, second := statusOf(ctx, t, repository, analyzing), statusOf(ctx, t, repository, delivering)
	waiting, untouched := statusOf(ctx, t, repository, backoff), statusOf(ctx, t, repository, fresh)
	if released != 2 || err != nil || first.AnalysisAttempts != 1 || second.DeliveryAttempts != 1 {
		t.Fatalf("released %d, %v; attempts %d %d", released, err, first.AnalysisAttempts, second.DeliveryAttempts)
	}
	if first.NextAttemptAt.After(later) || second.NextAttemptAt.After(later) || !waiting.NextAttemptAt.Equal(adviceNow.Add(delay)) || untouched.AnalysisAttempts != 0 {
		t.Fatalf("next attempts: %v %v %v", first.NextAttemptAt, second.NextAttemptAt, waiting.NextAttemptAt)
	}
}
