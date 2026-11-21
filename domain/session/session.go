// Package session holds the record that lets a conversation resume its agent session.
package session

import "context"

// Record is the agent session of one conversation: a chat with an optional topic (nil is the main conversation).
type Record struct {
	ChatID       string
	ThreadID     *string
	ACPSessionID string
	Agent        string
	ProjectID    *int64
	SystemPrompt *string
	Summary      *string
}

// Repository stores session records, one per chat and topic.
type Repository interface {
	// Get returns the record, or nil when the conversation has none.
	Get(ctx context.Context, chatID string, threadID *string) (*Record, error)
	// Upsert writes the session id, agent, project and system prompt of a conversation, keeping its summary.
	Upsert(ctx context.Context, record Record) error
}
