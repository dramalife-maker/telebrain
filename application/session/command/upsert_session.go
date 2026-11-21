// Package command holds the session write use cases.
package command

import (
	"context"
	"fmt"
	"strings"

	"telebrain/domain/session"
)

// UpsertSession records the agent session of a conversation.
type UpsertSession struct {
	repository session.Repository
}

// NewUpsertSession creates the command.
func NewUpsertSession(repository session.Repository) *UpsertSession {
	return &UpsertSession{repository: repository}
}

// Handle writes the record; the chat id, session id and agent name must not be blank.
func (command *UpsertSession) Handle(ctx context.Context, record session.Record) error {
	if strings.TrimSpace(record.ChatID) == "" || strings.TrimSpace(record.ACPSessionID) == "" || strings.TrimSpace(record.Agent) == "" {
		return fmt.Errorf("session record needs a chat id, a session id and an agent")
	}
	return command.repository.Upsert(ctx, record)
}
