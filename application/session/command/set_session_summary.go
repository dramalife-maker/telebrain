package command

import (
	"context"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/session"
)

// SetSessionSummary stores the continuation summary of a conversation.
type SetSessionSummary struct {
	repository session.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewSetSessionSummary creates the command; now is time.Now in production.
func NewSetSessionSummary(repository session.Repository, publisher event.Publisher, now func() time.Time) *SetSessionSummary {
	return &SetSessionSummary{repository: repository, publisher: publisher, now: now}
}

// Handle writes the summary of the conversation's session row; an empty text clears it.
func (command *SetSessionSummary) Handle(ctx context.Context, chatID string, threadID *string, summary string) error {
	if err := command.repository.SetSummary(ctx, chatID, threadID, summary, command.now()); err != nil {
		return err
	}
	command.publisher.Publish(event.TopicSessions)
	return nil
}
