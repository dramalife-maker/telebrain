package command

import (
	"context"

	"telebrain/domain/event"
	"telebrain/domain/session"
)

// DeleteSession removes the session record of a conversation.
type DeleteSession struct {
	repository session.Repository
	publisher  event.Publisher
}

// NewDeleteSession creates the command.
func NewDeleteSession(repository session.Repository, publisher event.Publisher) *DeleteSession {
	return &DeleteSession{repository: repository, publisher: publisher}
}

// Handle deletes the record so the conversation opens a new agent session next time.
func (command *DeleteSession) Handle(ctx context.Context, chatID string, threadID *string) error {
	if err := command.repository.Delete(ctx, chatID, threadID); err != nil {
		return err
	}
	command.publisher.Publish(event.TopicSessions)
	return nil
}
