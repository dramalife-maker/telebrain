// Package fake holds an in-memory session repository for tests.
package fake

import (
	"context"
	"sync"

	"telebrain/domain/session"
)

// Sessions is an in-memory session.Repository.
type Sessions struct {
	mutex sync.Mutex
	rows  map[string]session.Record
	// FailWith makes every call fail with this error when set.
	FailWith error
}

var _ session.Repository = (*Sessions)(nil)

// NewSessions creates an empty repository.
func NewSessions() *Sessions { return &Sessions{rows: map[string]session.Record{}} }

func key(chatID string, threadID *string) string {
	if threadID == nil {
		return chatID + "|"
	}
	return chatID + "|" + *threadID
}

// Get implements session.Repository.
func (repository *Sessions) Get(_ context.Context, chatID string, threadID *string) (*session.Record, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[key(chatID, threadID)]
	if !isStored {
		return nil, nil
	}
	return &row, nil
}

// Upsert implements session.Repository.
func (repository *Sessions) Upsert(_ context.Context, record session.Record) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	repository.rows[key(record.ChatID, record.ThreadID)] = record
	return nil
}
