package inbox

import (
	"context"
	"fmt"
	"strconv"

	todocommand "telebrain/application/todo/command"
	tododto "telebrain/application/todo/dto"
	domain "telebrain/domain/inbox"
)

// MytodoSink adds a candidate to the built-in todos; the reference it returns is the number of the new todo.
type MytodoSink struct {
	create *todocommand.CreateTodo
}

var _ domain.TodoSink = (*MytodoSink)(nil)

// NewMytodoSink creates the sink on the todo creation use case.
func NewMytodoSink(create *todocommand.CreateTodo) *MytodoSink { return &MytodoSink{create: create} }

// Add implements inbox.TodoSink: the content is the title source, and the source of the todo is the message.
func (sink *MytodoSink) Add(ctx context.Context, record domain.Record, content string) (string, error) {
	id, err := sink.create.Handle(ctx, tododto.CreateTodoInput{
		Title: domain.TodoTitle(content), Content: content,
		Source: tododto.Source{InboxCandidate: &tododto.InboxCandidateSource{ChatID: record.ChatID, ThreadID: record.ThreadID, MessageID: record.MessageID}},
	})
	if err != nil {
		return "", fmt.Errorf("create todo: %w", err)
	}
	return strconv.FormatInt(id, 10), nil
}
