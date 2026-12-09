package inbox

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"telebrain/application/todo/dto"
	"telebrain/domain/entityref"
	domain "telebrain/domain/inbox"

	"pkg/taipei"
)

// TodoCreator is the CreateTodo command.
type TodoCreator interface {
	Handle(ctx context.Context, input dto.CreateTodoInput) (int64, error)
}

// todoTextPattern is the reply to the notice of an advice that became a todo: advice id, todo id and title.
const todoTextPattern = "建議 %s 已轉待辦 %s：%s"

// taiwanDay is the date a re-evaluation prompt is told.
func taiwanDay(now time.Time) string { return taipei.In(now).Format(time.DateOnly) }

// reevalLevel is what a re-evaluation of the member may decide: everything when the triggers hold an operator record
// newer than its watermark, a closing resolution when the operator spoke in its chat and topic since it was sent, and
// neither otherwise.
func (runner *AdviceRunner) reevalLevel(member domain.AdviceBatch, triggers []domain.Record) (domain.ReevalLevel, error) {
	if slices.ContainsFunc(triggers, func(record domain.Record) bool {
		return record.Direction == domain.Out && (member.ReevalWatermark == nil || record.MessageID > *member.ReevalWatermark)
	}) {
		return domain.ReevalWithReply, nil
	}
	replied, err := runner.operatorRepliedSinceSent(member)
	if err != nil || !replied {
		return domain.ReevalFollowUp, err
	}
	return domain.ReevalAfterReply, nil
}

// operatorRepliedSinceSent reads the captured chat for a message of the operator as themselves in the source topic after
// the advice was sent; automatic questions are not captured as the operator's.
func (runner *AdviceRunner) operatorRepliedSinceSent(batch domain.AdviceBatch) (bool, error) {
	if batch.SentAt == nil {
		return false, nil
	}
	records, err := runner.Store.Read(batch.SourceChatID)
	if err != nil {
		return false, fmt.Errorf("read the chat of advice %d: %w", batch.ID, err)
	}
	return slices.ContainsFunc(records, func(record domain.Record) bool {
		at, err := time.Parse(time.RFC3339, record.Date)
		return record.Direction == domain.Out && record.ThreadKey() == batch.SourceThreadKey && err == nil && at.After(*batch.SentAt)
	}), nil
}

// addTodo makes the commitment of the operator a todo of the advice and says so under its notice; an advice that is no
// longer open or has a todo already is left alone. A failure is logged and not tried again.
func (runner *AdviceRunner) addTodo(ctx context.Context, adviceID int64, todo domain.ReevalTodo, now time.Time) {
	batch, err := runner.Repo.Get(ctx, adviceID)
	if err != nil {
		slog.ErrorContext(ctx, "inbox advice todo could not read the advice", "batch", adviceID, "error", err)
		return
	}
	if !batch.Open() || batch.HasTodo() || runner.Todos == nil {
		return
	}
	// the advice source links the todo to the advice in the transaction that stores it
	input := dto.CreateTodoInput{Title: todo.Title, Source: dto.Source{AdviceID: &adviceID}}
	if todo.DueDate != "" {
		input.DueAt = &todo.DueDate
	}
	todoID, err := runner.Todos.Handle(ctx, input)
	if err != nil {
		slog.ErrorContext(ctx, "inbox advice todo could not be created", "batch", adviceID, "error", err)
		return
	}
	reference := strconv.FormatInt(todoID, 10)
	linked, err := runner.Repo.Get(ctx, adviceID)
	if err != nil || !slices.Contains(linked.TodoIDs, todoID) {
		slog.ErrorContext(ctx, "inbox advice todo was created but not linked", "batch", adviceID, "todo", todoID, "error", err)
		return
	}
	runner.replyToNotice(ctx, batch, fmt.Sprintf(todoTextPattern, entityref.Format(entityref.Advice, adviceID), displayReference(reference), todo.Title), now)
}
