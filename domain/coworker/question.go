// Package coworker holds the questions coworker groups forward to the owner.
package coworker

import (
	"context"
	"errors"
	"time"
)

// Limits of forwarded questions, the lengths in characters.
const (
	MaxPendingPerChat = 10
	MaxQuestionChars  = 500
	MaxAskerChars     = 100
	MaxAnswerChars    = 2000
	// Retention is how long a question is kept, pending ones included.
	Retention = 30 * 24 * time.Hour
)

// Status is where a forwarded question stands.
type Status string

// The statuses of a question.
const (
	StatusPending   Status = "pending"
	StatusAnswered  Status = "answered"
	StatusDismissed Status = "dismissed"
)

// Question is one question a coworker group forwarded. ThreadID is its topic, nil for none; AskerMessageID is the message
// the answer replies to. NoticeChatID and NoticeMessageID are the home message about it, nil until it was sent.
type Question struct {
	ID              int64
	ChatID          int64
	ThreadID        *int64
	AskerName       string
	AskerMessageID  int64
	Text            string
	Status          Status
	NoticeChatID    *int64
	NoticeMessageID *int64
	Answer          *string
}

// Failures of the question store.
var (
	ErrNotFound = errors.New("question not found")
	ErrTooMany  = errors.New("the chat has too many pending questions")
)

// Repository stores the forwarded questions.
type Repository interface {
	// Create stores a pending question; ErrTooMany when the chat already has MaxPendingPerChat pending ones.
	Create(ctx context.Context, question Question, now time.Time) (int64, error)
	// HasPending reports whether the chat has a pending question with exactly this text.
	HasPending(ctx context.Context, chatID int64, text string) (bool, error)
	// SetNotice records the home message about the question.
	SetNotice(ctx context.Context, id, chatID, messageID int64) error
	// Get returns the question, or ErrNotFound.
	Get(ctx context.Context, id int64) (Question, error)
	// ByNotice returns the question the home message is about, or ErrNotFound.
	ByNotice(ctx context.Context, chatID, messageID int64) (Question, error)
	// Answer turns a pending question into answered with the text; false when it is not pending.
	Answer(ctx context.Context, id int64, answer string, now time.Time) (bool, error)
	// Reopen turns an answered question back into pending, for an answer that could not be sent.
	Reopen(ctx context.Context, id int64) error
	// Dismiss turns a pending question into dismissed; false when it is not pending.
	Dismiss(ctx context.Context, id int64, now time.Time) (bool, error)
	// Prune deletes the questions created before cutoff.
	Prune(ctx context.Context, cutoff time.Time) (int64, error)
}
