// Package command holds the session write use cases.
package command

import (
	"context"
	"fmt"
	"strings"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/session"
)

// UpsertSession records the agent session of a conversation.
type UpsertSession struct {
	repository session.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewUpsertSession creates the command; now is time.Now in production.
func NewUpsertSession(repository session.Repository, publisher event.Publisher, now func() time.Time) *UpsertSession {
	return &UpsertSession{repository: repository, publisher: publisher, now: now}
}

// Handle writes the record; the chat id, session id and agent name must not be blank.
func (command *UpsertSession) Handle(ctx context.Context, record session.Record) error {
	if strings.TrimSpace(record.ChatID) == "" || strings.TrimSpace(record.AgentSessionID) == "" || record.Agent == nil || strings.TrimSpace(*record.Agent) == "" {
		return fmt.Errorf("session record needs a chat id, a session id and an agent")
	}
	if err := command.repository.Upsert(ctx, record, command.now()); err != nil {
		return err
	}
	command.publisher.Publish(event.TopicSessions)
	return nil
}
