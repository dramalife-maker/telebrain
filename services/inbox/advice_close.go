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

// reevalLevel is what a re-evaluation of the member may decide: the tracked level for a tracked member, everything
// when the triggers hold an operator record newer than its watermark (but for track when it has a todo), a closing resolution when the operator spoke in
// its chat and topic since it was sent, a resolution of a finished matter when its reply was sent automatically, and
// neither otherwise.
func (runner *AdviceRunner) reevalLevel(ctx context.Context, member domain.AdviceBatch, triggers []domain.Record) (domain.ReevalLevel, error) {
	if domain.StoredKind(member.ResultJSON) == domain.KindTrack {
		return domain.ReevalTracked, nil
	}
	if slices.ContainsFunc(triggers, func(record domain.Record) bool {
		return record.Direction == domain.Out && (member.ReevalWatermark == nil || record.MessageID > *member.ReevalWatermark)
	}) {
		if member.HasTodo() {
			return domain.ReevalWithReplyHasTodo, nil
		}
		return domain.ReevalWithReply, nil
	}
	replied, err := runner.operatorRepliedSinceSent(member)
	if err != nil {
		return domain.ReevalFollowUp, err
	}
	if replied {
		return domain.ReevalAfterReply, nil
	}
	answered, err := runner.automaticallyAnswered(ctx, member.ID)
	if err != nil || !answered {
		return domain.ReevalFollowUp, err
	}
	return domain.ReevalAfterAutoSend, nil
}

// automaticallyAnswered reports whether an automatic send went out for the advice.
func (runner *AdviceRunner) automaticallyAnswered(ctx context.Context, id int64) (bool, error) {
	if runner.Outbound == nil {
		return false, nil
	}
	records, err := runner.Outbound.ListForAdvice(ctx, id)
	if err != nil {
		return false, fmt.Errorf("read the sends of advice %d: %w", id, err)
	}
	return slices.ContainsFunc(records, func(record domain.OutboundRecord) bool {
		return record.Origin == domain.OutboundAuto && record.Status == domain.OutboundSent
	}), nil
}

// noticeResolved edits the notice of an advice a re-evaluation resolved; one that stays open for the owner keeps it.
func (runner *AdviceRunner) noticeResolved(ctx context.Context, batch domain.AdviceBatch, at time.Time) {
	current, err := runner.Repo.Get(ctx, batch.ID)
	if err != nil {
		slog.ErrorContext(ctx, "inbox advice read after resolution failed", "batch", batch.ID, "error", err)
		return
	}
	if current.ResolvedAt == nil {
		return
	}
	batch.ResolvedAt = &at
	runner.editNotice(ctx, batch, domain.FormatResolvedAdviceNotice(batch, noticeLimit), noKeyboard())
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

// originOf is the latest inbound message the advice owns, as it goes into a todo; found is false when it cannot be read.
func (runner *AdviceRunner) originOf(ctx context.Context, adviceID int64) (origin string, found bool) {
	source, owned, err := runner.Repo.LatestOwnedInbound(ctx, adviceID)
	if err != nil || !owned {
		if err != nil {
			slog.WarnContext(ctx, "inbox advice todo could not read its source", "batch", adviceID, "error", err)
		}
		return "", false
	}
	var thread *string
	if source.ThreadKey != "" {
		thread = &source.ThreadKey
	}
	record, found, err := runner.Store.Find(source.ChatID, thread, source.MessageID)
	if err != nil || !found {
		slog.WarnContext(ctx, "inbox advice todo could not read its source message", "batch", adviceID, "error", err)
		return "", false
	}
	return domain.RecordOrigin(record), true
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
	origin, found := runner.originOf(ctx, adviceID)
	if content, readable := domain.AdviceContent(batch.ResultJSON, batch.AnswersJSON, origin); readable {
		input.Content = content
		if found {
			input.Source.AdviceOrigin = &origin
		}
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
