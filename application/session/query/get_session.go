// Package query holds the session read use cases.
package query

import (
	"context"

	"telebrain/domain/session"
)

// GetSession reads the recorded agent session of a conversation.
type GetSession struct {
	repository session.Repository
}

// NewGetSession creates the query.
func NewGetSession(repository session.Repository) *GetSession {
	return &GetSession{repository: repository}
}

// Handle returns the record, or nil when the conversation has none.
func (query *GetSession) Handle(ctx context.Context, chatID string, threadID *string) (*session.Record, error) {
	return query.repository.Get(ctx, chatID, threadID)
}
