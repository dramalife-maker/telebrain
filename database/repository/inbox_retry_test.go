package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	todocommand "telebrain/application/todo/command"
	"telebrain/application/todo/unit_test/fake"
	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

// interruptedCompletion is a candidate repository whose Complete fails the first time: the process "stopped" after the
// todo was made and before the candidate was marked captured.
type interruptedCompletion struct {
	domain.CandidateRepository
	interrupted bool
}

var errInterrupted = errors.New("the process stopped before the candidate was marked captured")

func (repository *interruptedCompletion) Complete(ctx context.Context, id int64, claim time.Time, todoRef string, now time.Time) error {
	if !repository.interrupted {
		repository.interrupted = true
		return errInterrupted
	}
	return repository.CandidateRepository.Complete(ctx, id, claim, todoRef, now)
}

// Feature: 收件匣待辦去重
//
//	Scenario: add 建好待辦後、標記 captured 前中斷；租約過期後重試，回傳同一個待辦編號，不建第二筆（go-inbox-todo-destination: Sinks are idempotent and do not leak the token）
//	  Given 真實資料庫的 mytodo 目的地，第一次 add 在 Complete 前中斷（候選仍被認領），注入的時鐘
//	  When 租約內重試，再走過 5 分鐘租約後重試
//	  Then 租約內重試回 ErrProcessing 且沒有新待辦；租約過期後重試回傳與第一次相同的 ref，候選成為 captured 並記同一個 ref；待辦表只有一筆
func Test_Add_RetryAfterAnInterruptedAddReturnsTheSameTodo(t *testing.T) {
	ctx, db, candidates := candidateDatabase(t)
	save(ctx, t, candidates, base, newCandidate(1))
	candidate, _ := candidates.FindByKey(ctx, -100777, "42", 1)
	todos := NewTodoRepository(db)
	clk := &clock{now: base.Add(time.Minute)}
	create := todocommand.NewCreateTodo(todos, &fake.Publisher{}, clk.Now)
	thread, text := "42", "請安排簡報"
	records := recordsFake{records: map[int64]domain.Record{1: {MessageID: 1, ChatID: -100777, ThreadID: &thread, Direction: domain.In, Text: &text}}}
	add := command.NewAddCandidate(&interruptedCompletion{CandidateRepository: candidates}, records, inbox.NewMytodoSink(create, todos), clk.Now)

	_, firstErr := add.Handle(ctx, candidate.ID)
	afterFirst, _ := candidates.Get(ctx, candidate.ID)
	var firstTodos []int64
	_ = db.WithContext(ctx).Raw("SELECT id FROM todos").Scan(&firstTodos).Error

	clk.advance(time.Minute)
	_, insideLease := add.Handle(ctx, candidate.ID)
	clk.advance(domain.ClaimLease)
	reference, retryErr := add.Handle(ctx, candidate.ID)

	done, _ := candidates.Get(ctx, candidate.ID)
	var allTodos []int64
	_ = db.WithContext(ctx).Raw("SELECT id FROM todos").Scan(&allTodos).Error
	if !errors.Is(firstErr, errInterrupted) || afterFirst.Status != domain.Pending || afterFirst.ClaimedAt == nil || len(firstTodos) != 1 {
		t.Fatalf("first add: %v, candidate %+v, todos %v", firstErr, afterFirst, firstTodos)
	}
	if !errors.Is(insideLease, domain.ErrProcessing) {
		t.Fatalf("retry inside the lease: %v", insideLease)
	}
	if retryErr != nil || reference != "1" || done.Status != domain.Captured || done.TodoRef == nil || *done.TodoRef != "1" || len(allTodos) != 1 {
		t.Fatalf("retry: %q %v, candidate %+v, todos %v", reference, retryErr, done, allTodos)
	}
}
