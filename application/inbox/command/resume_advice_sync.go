package command

import (
	"context"
	"fmt"
	"time"

	"telebrain/domain/inbox"
)

// ResumeAdviceSync writes the advice over the content of a todo and has the todo follow it again.
type ResumeAdviceSync struct {
	sync    inbox.AdviceSync
	records inbox.RecordFinder
	now     func() time.Time
}

// NewResumeAdviceSync creates the command; now is time.Now in production.
func NewResumeAdviceSync(sync inbox.AdviceSync, records inbox.RecordFinder, now func() time.Time) *ResumeAdviceSync {
	return &ResumeAdviceSync{sync: sync, records: records, now: now}
}

// Handle resumes the sync of the todo. The errors are those of inbox.AdviceSync.ResumeSync, inbox.ErrOriginMissing and
// database errors.
func (command *ResumeAdviceSync) Handle(ctx context.Context, todoID int64) error {
	sync, found, err := command.sync.SyncOfTodo(ctx, todoID)
	switch {
	case err != nil:
		return err
	case !found:
		return inbox.ErrTodoWithoutAdvice
	case sync.Closed:
		return inbox.ErrTodoClosed
	}
	origin := sync.Origin
	if origin == "" {
		if origin, err = command.originFromRecords(sync.Message); err != nil {
			return err
		}
	}
	return command.sync.ResumeSync(ctx, todoID, origin, command.now())
}

// originFromRecords makes the origin of the message again from the chat file.
func (command *ResumeAdviceSync) originFromRecords(message *inbox.SourceRef) (string, error) {
	if message == nil {
		return "", inbox.ErrOriginMissing
	}
	var thread *string
	if message.ThreadKey != "" {
		thread = &message.ThreadKey
	}
	record, found, err := command.records.Find(message.ChatID, thread, message.MessageID)
	if err != nil {
		return "", fmt.Errorf("read the inbox record: %w", err)
	}
	if !found {
		return "", inbox.ErrOriginMissing
	}
	return inbox.RecordOrigin(record), nil
}
