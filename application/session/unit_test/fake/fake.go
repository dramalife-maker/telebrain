// Package fake holds an in-memory session repository for tests.
package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"telebrain/domain/session"
)

// Sessions is an in-memory session.Repository.
type Sessions struct {
	mutex sync.Mutex
	rows  map[string]session.Record
	times map[string]time.Time
	// FailWith makes every call fail with this error when set.
	FailWith error
}

var _ session.Repository = (*Sessions)(nil)

// NewSessions creates an empty repository.
func NewSessions() *Sessions {
	return &Sessions{rows: map[string]session.Record{}, times: map[string]time.Time{}}
}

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
func (repository *Sessions) Upsert(_ context.Context, record session.Record, at time.Time) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	if existing, isStored := repository.rows[key(record.ChatID, record.ThreadID)]; isStored {
		record.Summary = existing.Summary
	}
	repository.rows[key(record.ChatID, record.ThreadID)] = record
	repository.times[key(record.ChatID, record.ThreadID)] = at
	return nil
}

// SetSummary implements session.Repository.
func (repository *Sessions) SetSummary(_ context.Context, chatID string, threadID *string, summary string, at time.Time) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[key(chatID, threadID)]
	if !isStored {
		return nil
	}
	row.Summary = nil
	if summary != "" {
		row.Summary = &summary
	}
	repository.rows[key(chatID, threadID)] = row
	repository.times[key(chatID, threadID)] = at
	return nil
}

// Delete implements session.Repository.
func (repository *Sessions) Delete(_ context.Context, chatID string, threadID *string) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	delete(repository.rows, key(chatID, threadID))
	delete(repository.times, key(chatID, threadID))
	return nil
}

// DeleteChat implements session.Repository.
func (repository *Sessions) DeleteChat(_ context.Context, chatID string) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	for stored, row := range repository.rows {
		if row.ChatID == chatID {
			delete(repository.rows, stored)
			delete(repository.times, stored)
		}
	}
	return nil
}

// List implements session.Repository.
func (repository *Sessions) List(context.Context) ([]session.Listing, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	var listings []session.Listing
	for _, row := range repository.rows {
		listings = append(listings, session.Listing{
			ChatID: row.ChatID, ThreadID: row.ThreadID, AgentSessionID: row.AgentSessionID, Agent: row.Agent, Summary: row.Summary,
			UpdatedAt: repository.times[key(row.ChatID, row.ThreadID)],
		})
	}
	sort.Slice(listings, func(left, right int) bool { return listings[left].ChatID < listings[right].ChatID })
	return listings, nil
}
