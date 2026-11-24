// Package session holds the record that lets a conversation resume its agent session.
package session

import (
	"context"
	"time"
)

// Record is the agent session of one conversation: a chat with an optional topic (nil is the main conversation).
// AgentSessionID is the id the agent gave the session; Agent is nil once the agent has been removed from the settings.
type Record struct {
	ChatID         string
	ThreadID       *string
	AgentSessionID string
	Agent          *string
	ProjectID      *int64
	SystemPrompt   *string
	Summary        *string
}

// Listing is a session row with the name of its project, as the console shows it; UpdatedAt is the stored text.
type Listing struct {
	ChatID         string
	ThreadID       *string
	AgentSessionID string
	Agent          *string
	ProjectName    *string
	Summary        *string
	UpdatedAt      time.Time
}

// Repository stores session records, one per chat and topic.
type Repository interface {
	// Get returns the record, or nil when the conversation has none.
	Get(ctx context.Context, chatID string, threadID *string) (*Record, error)
	// Upsert writes the session id, agent, project and system prompt of a conversation, keeping its summary; at is the update time.
	Upsert(ctx context.Context, record Record, at time.Time) error
	// SetSummary stores the continuation summary of a conversation; an empty text clears it.
	SetSummary(ctx context.Context, chatID string, threadID *string, summary string, at time.Time) error
	// Delete removes the record of a conversation; a conversation without a record is not an error.
	Delete(ctx context.Context, chatID string, threadID *string) error
	// List returns every session, the most recently updated first.
	List(ctx context.Context) ([]Listing, error)
}
