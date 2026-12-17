package repository

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

type adviceAcceptFixture struct {
	ctx        context.Context
	db         *gorm.DB
	advice     *InboxAdviceRepository
	candidates *InboxCandidateRepository
	sink       *sinkFake
	accept     *command.AcceptAdvice
	id         int64
}

// newAcceptFixture has a sent advice that owns message 7 of the chat, whose raw record exists.
func newAcceptFixture(t *testing.T) *adviceAcceptFixture {
	t.Helper()
	ctx, db, advice := adviceDatabase(t)
	candidates := NewInboxCandidateRepository(db)
	batch := newBatch(7)
	id, _, err := advice.CreateBatch(ctx, batch, adviceNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() (bool, error){
		func() (bool, error) { return advice.ReserveAnalysis(ctx, id, adviceNow, 3, 10*time.Minute) },
		func() (bool, error) {
			return advice.RecordSuccess(ctx, id, `{"decision":"suggest","summary":"s"}`, adviceNow)
		},
		func() (bool, error) { return advice.ReserveDelivery(ctx, id, adviceNow, 3, 10*time.Minute) },
		func() (bool, error) { return advice.RecordDeliverySuccess(ctx, id, 900, nil, adviceNow) },
	} {
		if ok, err := step(); err != nil || !ok {
			t.Fatalf("prepare: %v %v", ok, err)
		}
	}
	thread, text, title := "42", "請安排簡報", "工作群"
	records := recordsFake{records: map[int64]inbox.Record{7: {MessageID: 7, ChatID: -100, ThreadID: &thread, Direction: inbox.In, Text: &text, ChatTitle: &title, Date: "2026-11-22T11:30:00+08:00"}}}
	_, reference := realTodo(ctx, t, db)
	sink := &sinkFake{entered: make(chan struct{}, 4), release: make(chan struct{}), reference: "#" + reference}
	close(sink.release)
	add := command.NewAddCandidate(candidates, records, sink, func() time.Time { return adviceNow })
	return &adviceAcceptFixture{
		ctx: ctx, db: db, advice: advice, candidates: candidates, sink: sink, id: id,
		accept: command.NewAcceptAdvice(advice, candidates, records, add, func() time.Time { return adviceNow }),
	}
}

// Feature: 主動建議加入待辦
//
// spectra-scenario: entity-id-prefix / Console and Mini App show the same id as the AI
//
//	Scenario: 沒有候選列的建議也能加入待辦：以原始訊息建立候選、呼叫目的地、把 ref 寫回建議；再按一次回 AlreadyAdded 且不再呼叫目的地（go-inbox-advice: Telegram add-to-todo from the Advice notice）
//	  Given 一個 sent 建議持有訊息 7，沒有對應的候選
//	  When 加入待辦兩次
//	  Then 第一次 Added 帶純數字 ref 1（目的地回 #1 也去掉 #），建議連到待辦 1，候選為 captured；第二次 AlreadyAdded 帶 ref 1；目的地只被呼叫一次
func Test_AcceptAdvice_AddsASourceThatHasNoCandidate(t *testing.T) {
	fixture := newAcceptFixture(t)

	first, firstErr := fixture.accept.Handle(fixture.ctx, fixture.id)
	second, secondErr := fixture.accept.Handle(fixture.ctx, fixture.id)

	advice, _ := fixture.advice.Get(fixture.ctx, fixture.id)
	candidate, _ := fixture.candidates.FindByKey(fixture.ctx, -100, "42", 7)
	if firstErr != nil || secondErr != nil || first.Outcome != command.AdviceAdded || first.Ref != "1" || second.Outcome != command.AdviceAlreadyAdded || second.Ref != "1" {
		t.Fatalf("first %+v %v, second %+v %v", first, firstErr, second, secondErr)
	}
	if !slices.Equal(advice.TodoIDs, []int64{1}) || candidate.Status != inbox.Captured || fixture.sink.calls() != 1 {
		t.Fatalf("advice %+v, candidate %+v, calls %d", advice, candidate, fixture.sink.calls())
	}
}

// Feature: 主動建議加入待辦
//
//	Scenario: 來源已被 digest 按鈕加入待辦時，補寫建議的 todo_ref 並回 AlreadyAdded，不再呼叫目的地（go-inbox-advice: Advice state writes are conditional）
//	  Given 一個 sent 建議，其來源訊息 7 的候選已是 captured、todo_ref 為 #5
//	  When 加入待辦
//	  Then 回 AlreadyAdded 帶純數字 ref 5；建議連到待辦；目的地沒有被呼叫
func Test_AcceptAdvice_BackfillsTheTodoRefOfACapturedSource(t *testing.T) {
	fixture := newAcceptFixture(t)
	text, title := "請安排簡報", "工作群"
	record := inbox.NewCandidate{ChatID: -100, ThreadKey: "42", MessageID: 7, Label: "x", ChatTitle: &title, Text: text}
	candidate, err := fixture.candidates.Ensure(fixture.ctx, record, adviceNow)
	if err != nil {
		t.Fatal(err)
	}
	secondID, secondRef := realTodo(fixture.ctx, t, fixture.db)
	claim, _ := fixture.candidates.Claim(fixture.ctx, candidate.ID, adviceNow)
	if err := fixture.candidates.Complete(fixture.ctx, candidate.ID, claim, "#"+secondRef, adviceNow); err != nil {
		t.Fatal(err)
	}

	result, err := fixture.accept.Handle(fixture.ctx, fixture.id)

	advice, _ := fixture.advice.Get(fixture.ctx, fixture.id)
	if err != nil || result.Outcome != command.AdviceAlreadyAdded || result.Ref != secondRef || !slices.Equal(advice.TodoIDs, []int64{secondID}) || fixture.sink.calls() != 0 {
		t.Fatalf("result %+v %v, advice %+v, calls %d", result, err, advice, fixture.sink.calls())
	}
}

// Feature: 主動建議加入待辦
//
//	Scenario: 失敗與不能加入的狀態各有結果，且失敗不寫 todo_ref（go-inbox-advice: Telegram add-to-todo from the Advice notice）
//	  Given 目的地失敗的建議；已結案的建議；不存在的建議；沒有來源的建議；來源訊息已不在檔案裡的建議
//	  When 各自加入待辦
//	  Then 依序為 Failed（帶原因、todo_ref 仍空）、InvalidState、NotFound、NoSource、SourceMissing
func Test_AcceptAdvice_Outcomes(t *testing.T) {
	failing := newAcceptFixture(t)
	failing.sink.failure = errors.New("notion 掛了")
	failed, failedErr := failing.accept.Handle(failing.ctx, failing.id)
	stillOpen, _ := failing.advice.Get(failing.ctx, failing.id)

	closed := newAcceptFixture(t)
	_, _ = closed.advice.CommitReevalResolved(closed.ctx, closed.id, inbox.AdviceState{}, adviceNow, 9, nil)
	closedResult, _ := closed.accept.Handle(closed.ctx, closed.id)
	missing, _ := closed.accept.Handle(closed.ctx, 999)

	noSource := newAcceptFixture(t)
	if err := noSource.advice.db.WithContext(noSource.ctx).Exec(`DELETE FROM inbox_advice_inputs`).Error; err != nil {
		t.Fatal(err)
	}
	noSourceResult, _ := noSource.accept.Handle(noSource.ctx, noSource.id)

	gone := newAcceptFixture(t)
	goneAccept := command.NewAcceptAdvice(gone.advice, gone.candidates, recordsFake{records: map[int64]inbox.Record{}},
		command.NewAddCandidate(gone.candidates, recordsFake{records: map[int64]inbox.Record{}}, gone.sink, func() time.Time { return adviceNow }), func() time.Time { return adviceNow })
	goneResult, _ := goneAccept.Handle(gone.ctx, gone.id)

	if failedErr != nil || failed.Outcome != command.AdviceFailed || failed.Reason != "notion 掛了" || stillOpen.TodoRef != nil {
		t.Fatalf("failed %+v %v, advice %+v", failed, failedErr, stillOpen)
	}
	if closedResult.Outcome != command.AdviceInvalidState || missing.Outcome != command.AdviceNotFound || noSourceResult.Outcome != command.AdviceNoSource || goneResult.Outcome != command.AdviceSourceMissing {
		t.Fatalf("closed %v, missing %v, no source %v, gone %v", closedResult.Outcome, missing.Outcome, noSourceResult.Outcome, goneResult.Outcome)
	}
}
