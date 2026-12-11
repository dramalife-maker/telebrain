package inbox

import (
	"context"
	"errors"
)

// ErrRecordNotFound is a candidate whose raw message is no longer in the chat file.
var ErrRecordNotFound = errors.New("inbox record not found")

// SinkError is a todo destination that refused or failed an add.
type SinkError struct{ Reason string }

// Error implements error.
func (err *SinkError) Error() string { return err.Reason }

// TodoSink is where a candidate is added: it returns the opaque reference of the todo it made.
type TodoSink interface {
	Add(ctx context.Context, record Record, title, content string) (reference string, err error)
}

// TodoFinder finds the todo an inbox message was already added as.
type TodoFinder interface {
	// FindInboxTodo returns the id of the oldest todo made from the message; found is false when there is none.
	FindInboxTodo(ctx context.Context, chatID int64, threadID *string, messageID int64) (id int64, found bool, err error)
}

// RecordFinder finds a raw message in the chat files.
type RecordFinder interface {
	// Find returns the record of a message; found is false when it is not in the file.
	Find(chatID int64, threadID *string, messageID int64) (record Record, found bool, err error)
}
