package inbox

import (
	"context"
	"errors"
	"time"
)

// AdviceSyncState is how the content of a todo stands to the advice it is linked to; "" for a todo without advice.
type AdviceSyncState string

// States of the sync of a todo with its advice.
const (
	// AdviceSyncNone is a todo whose content was never recorded as written from its advice.
	AdviceSyncNone AdviceSyncState = "none"
	// AdviceSyncing is a todo that holds what was last written from its advice.
	AdviceSyncing AdviceSyncState = "syncing"
	// AdviceSyncStopped is a todo whose content was changed since it was last written from its advice.
	AdviceSyncStopped AdviceSyncState = "stopped"
)

// Errors of resuming the sync of a todo.
var (
	// ErrTodoWithoutAdvice is a todo that is linked to no advice.
	ErrTodoWithoutAdvice = errors.New("todo has no advice")
	// ErrTodoClosed is a todo that is done or cancelled.
	ErrTodoClosed = errors.New("todo is closed")
	// ErrOriginMissing is a todo without an origin whose source message is no longer in the chat file.
	ErrOriginMissing = errors.New("the source message of the todo is gone")
	// ErrAdviceUnreadable is an advice without a readable result.
	ErrAdviceUnreadable = errors.New("advice has no readable result")
)

// TodoSync is what the sync of a todo with its advice is made of.
type TodoSync struct {
	State  AdviceSyncState
	Closed bool
	// Origin is the origin kept in the source of the todo; "" without one.
	Origin string
	// Message is, for a todo without an origin, the message its origin is made of: the one its source names, else the
	// latest inbound message the advice owns; nil when there is neither.
	Message *SourceRef
}

// AdviceSync reads and resumes the sync of a todo with the advice it is linked to.
type AdviceSync interface {
	// SyncOfTodo reports found false for a todo without advice.
	SyncOfTodo(ctx context.Context, todoID int64) (sync TodoSync, found bool, err error)
	// ResumeSync writes the content of the advice over the content of the todo, records it and keeps origin in the
	// source of the todo, in one transaction. The errors are ErrTodoWithoutAdvice, ErrTodoClosed and ErrAdviceUnreadable.
	ResumeSync(ctx context.Context, todoID int64, origin string, now time.Time) error
}
