package repository

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
)

// recordsFake is a RecordFinder over a fixed set of records.
type recordsFake struct{ records map[int64]inbox.Record }

func (fake recordsFake) Find(_ int64, _ *string, messageID int64) (inbox.Record, bool, error) {
	record, found := fake.records[messageID]
	return record, found, nil
}

// sinkFake is a TodoSink that can block inside Add until released, so a test decides when the add is "in progress".
type sinkFake struct {
	mutex     sync.Mutex
	contents  []string
	entered   chan struct{}
	release   chan struct{}
	reference string
	failure   error
}

func newBlockingSink() *sinkFake {
	return &sinkFake{entered: make(chan struct{}, 4), release: make(chan struct{}), reference: "#12"}
}

func (sink *sinkFake) Add(ctx context.Context, _ inbox.Record, _, content string) (string, error) {
	sink.mutex.Lock()
	sink.contents = append(sink.contents, content)
	sink.mutex.Unlock()
	sink.entered <- struct{}{}
	select {
	case <-sink.release:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return sink.reference, sink.failure
}

func (sink *sinkFake) calls() int {
	sink.mutex.Lock()
	defer sink.mutex.Unlock()
	return len(sink.contents)
}

// clock is an injectable time source.
type clock struct {
	mutex sync.Mutex
	now   time.Time
}

func (c *clock) Now() time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.now
}

func (c *clock) advance(by time.Duration) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.now = c.now.Add(by)
}

func addFixture(t *testing.T, sink *sinkFake) (context.Context, *InboxCandidateRepository, *command.AddCandidate, *command.DismissCandidate, *clock, int64) {
	t.Helper()
	ctx, _, repository := candidateDatabase(t)
	save(ctx, t, repository, base, newCandidate(1))
	candidate, _ := repository.FindByKey(ctx, -100777, "42", 1)
	thread := "42"
	text := "請安排簡報"
	records := recordsFake{records: map[int64]inbox.Record{1: {MessageID: 1, ChatID: -100777, ThreadID: &thread, Direction: inbox.In, Text: &text}}}
	clk := &clock{now: base.Add(time.Minute)}
	return ctx, repository, command.NewAddCandidate(repository, records, sink, clk.Now), command.NewDismissCandidate(repository, clk.Now), clk, candidate.ID
}

// Feature: 收件匣候選動作
//
//	Scenario: add 進行中（假 sink 卡在呼叫裡）時 dismiss 被拒，add 完成後候選為 captured（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一筆 pending 候選，add 已認領並卡在 sink 呼叫中
//	  When 此時 dismiss，再放行 sink
//	  Then dismiss 回 ErrProcessing；add 回傳 sink 的 ref；候選為 captured 且 todo_ref 為該 ref，claimed_at 清空；sink 收到的內容含 id 標記
func Test_Add_BlocksDismissWhileTheSinkRuns(t *testing.T) {
	sink := newBlockingSink()
	ctx, repository, add, dismiss, _, id := addFixture(t, sink)
	done := make(chan error, 1)
	var reference string
	go func() {
		var err error
		reference, err = add.Handle(ctx, id)
		done <- err
	}()
	<-sink.entered

	dismissErr := dismiss.Handle(ctx, id)
	duringAdd, _ := repository.Get(ctx, id)
	close(sink.release)
	addErr := <-done

	after, _ := repository.Get(ctx, id)
	if !errors.Is(dismissErr, inbox.ErrProcessing) || duringAdd.Status != inbox.Pending || duringAdd.ClaimedAt == nil {
		t.Fatalf("dismiss during add: %v, candidate %+v", dismissErr, duringAdd)
	}
	if addErr != nil || reference != "#12" || after.Status != inbox.Captured || after.TodoRef == nil || *after.TodoRef != "#12" || after.ClaimedAt != nil {
		t.Fatalf("add: %v %q, candidate %+v", addErr, reference, after)
	}
	if sink.calls() != 1 || !strings.Contains(sink.contents[0], "id: -100777:42:1") {
		t.Fatalf("sink calls %d: %q", sink.calls(), sink.contents)
	}
}

// Feature: 收件匣候選動作
//
//	Scenario: 同一候選同時兩個 add，後到的回 ErrProcessing 且不呼叫 sink（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一個 add 卡在 sink 呼叫中
//	  When 第二個 add 對同一候選
//	  Then 第二個回 ErrProcessing；sink 只被呼叫一次
func Test_Add_SecondAddIsRefusedWhileTheFirstRuns(t *testing.T) {
	sink := newBlockingSink()
	ctx, _, add, _, _, id := addFixture(t, sink)
	done := make(chan error, 1)
	go func() { _, err := add.Handle(ctx, id); done <- err }()
	<-sink.entered

	_, secondErr := add.Handle(ctx, id)
	close(sink.release)
	firstErr := <-done

	if !errors.Is(secondErr, inbox.ErrProcessing) || firstErr != nil || sink.calls() != 1 {
		t.Fatalf("second %v, first %v, sink calls %d", secondErr, firstErr, sink.calls())
	}
}

// Feature: 收件匣候選動作
//
//	Scenario: add 當掉（認領後沒有完成）超過 5 分鐘租約後，下一個 add 重新認領並完成；舊的 add 之後完成時不覆蓋（go-inbox-candidates: Candidate actions are claimed）
//	  Given 第一個 add 卡在 sink 呼叫中，時鐘走過 5 分鐘又 1 秒
//	  When 第二個 add 執行並完成，再放行第一個
//	  Then 第二個 add 成功使候選 captured 為第二個 ref；第一個 add 回 ErrClaimLost，候選仍是第二個的結果
func Test_Add_ExpiredLeaseIsClaimedAgain(t *testing.T) {
	staleSink := newBlockingSink()
	ctx, repository, staleAdd, _, clk, id := addFixture(t, staleSink)
	staleDone := make(chan error, 1)
	go func() { _, err := staleAdd.Handle(ctx, id); staleDone <- err }()
	<-staleSink.entered
	clk.advance(inbox.ClaimLease + time.Second)

	freshSink := newBlockingSink()
	freshSink.reference = "#99"
	thread, text := "42", "請安排簡報"
	records := recordsFake{records: map[int64]inbox.Record{1: {MessageID: 1, ChatID: -100777, ThreadID: &thread, Direction: inbox.In, Text: &text}}}
	freshAdd := command.NewAddCandidate(repository, records, freshSink, clk.Now)
	freshDone := make(chan error, 1)
	go func() { _, err := freshAdd.Handle(ctx, id); freshDone <- err }()
	<-freshSink.entered
	close(freshSink.release)
	freshErr := <-freshDone
	close(staleSink.release)
	staleErr := <-staleDone

	after, _ := repository.Get(ctx, id)
	if freshErr != nil || !errors.Is(staleErr, inbox.ErrClaimLost) || after.Status != inbox.Captured || after.TodoRef == nil || *after.TodoRef != "#99" {
		t.Fatalf("fresh %v, stale %v, candidate %+v", freshErr, staleErr, after)
	}
}

// Feature: 收件匣候選動作
//
//	Scenario: sink 失敗或沒回 ref 時釋放認領、候選仍 pending，之後可重試或略過；錯誤帶 sink 的原因（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一個失敗的 sink 與一個沒有回 ref 的 sink
//	  When add
//	  Then 都回 *SinkError（原因分別是 sink 的錯誤與「todo 未回傳 ref」）；候選 pending 且沒有認領；之後 dismiss 成功
func Test_Add_SinkFailureReleasesTheClaim(t *testing.T) {
	failing := newBlockingSink()
	failing.failure = errors.New("notion 無回應")
	close(failing.release)
	ctx, repository, add, dismiss, _, id := addFixture(t, failing)

	_, failedErr := add.Handle(ctx, id)
	afterFailure, _ := repository.Get(ctx, id)

	failing.failure, failing.reference = nil, "  "
	_, noRefErr := add.Handle(ctx, id)
	afterNoRef, _ := repository.Get(ctx, id)
	dismissErr := dismiss.Handle(ctx, id)

	var sinkErr, noRefSinkErr *inbox.SinkError
	if !errors.As(failedErr, &sinkErr) || sinkErr.Reason != "notion 無回應" || !errors.As(noRefErr, &noRefSinkErr) || noRefSinkErr.Reason != "todo 未回傳 ref" {
		t.Fatalf("errors %v / %v", failedErr, noRefErr)
	}
	if afterFailure.Status != inbox.Pending || afterFailure.ClaimedAt != nil || afterNoRef.Status != inbox.Pending || afterNoRef.ClaimedAt != nil || dismissErr != nil {
		t.Fatalf("after failure %+v, after no ref %+v, dismiss %v", afterFailure, afterNoRef, dismissErr)
	}
}

// Feature: 收件匣候選動作
//
//	Scenario: 找不到原始訊息、候選不存在或已處理時不認領、不呼叫 sink（go-inbox-candidates: Candidate actions are claimed）
//	  Given 原始訊息已不在聊天檔的候選、已 dismissed 的候選、不存在的 id
//	  When add
//	  Then 依序回 ErrRecordNotFound、ErrAlreadyProcessed、ErrCandidateNotFound；sink 沒被呼叫；第一個候選沒有認領
func Test_Add_RefusalsDoNotTouchTheSink(t *testing.T) {
	sink := newBlockingSink()
	close(sink.release)
	ctx, repository, _, dismiss, clk, id := addFixture(t, sink)
	save(ctx, t, repository, base, newCandidate(2))
	second, _ := repository.FindByKey(ctx, -100777, "42", 2)
	_ = dismiss.Handle(ctx, second.ID)
	thread, text := "42", "x"
	records := recordsFake{records: map[int64]inbox.Record{2: {MessageID: 2, ChatID: -100777, ThreadID: &thread, Text: &text}}}
	add := command.NewAddCandidate(repository, records, sink, clk.Now)

	_, goneErr := add.Handle(ctx, id)
	_, processedErr := add.Handle(ctx, second.ID)
	_, missingErr := add.Handle(ctx, 999)

	first, _ := repository.Get(ctx, id)
	if !errors.Is(goneErr, inbox.ErrRecordNotFound) || !errors.Is(processedErr, inbox.ErrAlreadyProcessed) || !errors.Is(missingErr, inbox.ErrCandidateNotFound) || sink.calls() != 0 || first.ClaimedAt != nil {
		t.Fatalf("errors %v / %v / %v, sink calls %d, claim %v", goneErr, processedErr, missingErr, sink.calls(), first.ClaimedAt)
	}
}
