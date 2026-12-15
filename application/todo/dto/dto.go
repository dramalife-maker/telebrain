// Package dto holds the data transfer types of the todo application layer.
package dto

import (
	"telebrain/domain/todo"
)

// Todo sources recorded in source_type.
const (
	SourceManual      = "manual"
	SourceChat        = "chat"
	SourceInboxAdvice = "inbox_advice"
	// SourceInboxCandidate is a todo made from a message of the inbox digest.
	SourceInboxCandidate = "inbox_candidate"
	// SourceExternalMCP is a todo added by an outside AI client; its content is untrusted.
	SourceExternalMCP = "external_mcp"
)

// ManualSourceDetail is the source text stored for console-created todos.
const ManualSourceDetail = "{}"

// InboxCandidateSource is the message of an inbox candidate a todo was made from.
type InboxCandidateSource struct {
	ChatID int64
	// ThreadID is the forum topic as a decimal string; nil outside topics.
	ThreadID  *string
	MessageID int64
	// Origin is the message as it goes into a todo (inbox.RecordOrigin); blank stores none.
	Origin string
}

// Source says where a new todo came from. At most one kind applies, in this order: Manual, AdviceID, InboxCandidate, ExternalClientID, ChatID.
type Source struct {
	// Manual marks a todo written from the console.
	Manual bool
	// AdviceID references an inbox advice that must exist.
	AdviceID *int64
	// InboxCandidate is the digest candidate the todo was added from.
	InboxCandidate *InboxCandidateSource
	// ExternalClientID is the external MCP client that added the todo.
	ExternalClientID *int64
	// AdviceOrigin, set with AdviceID, is the source message of a todo whose content is made of the advice: it is
	// stored with the source, and the content is recorded as written from the advice.
	AdviceOrigin *string
	// ChatID and ThreadID identify the chat a todo was created in; both are trimmed, blank counts as absent.
	ChatID   string
	ThreadID string
}

// CreateTodoInput is a new todo. Title is required; Params is merged into empty parameters.
type CreateTodoInput struct {
	// Status is "open" or "doing"; nil is open.
	Status  *string
	Title   string
	Content string
	TypeID  *int64
	StartAt *string
	DueAt   *string
	Params  map[string]string
	Source  Source
}

// UpdateTodoInput is a partial update; fields left at their zero value are not changed.
// A nil Title keeps the title; a blank one is rejected.
type UpdateTodoInput struct {
	ID      int64
	Title   *string
	Content todo.OptionalString
	TypeID  todo.OptionalInt64
	StartAt todo.OptionalString
	DueAt   todo.OptionalString
	Status  *string
	// Params is merged into the stored parameters when it is not nil.
	Params map[string]string
	// Advice links the todo to an inbox advice when Set with a value and unlinks it when Set with nil.
	Advice todo.OptionalInt64
}

// SetStatusResult is the outcome of changing only the status.
type SetStatusResult struct {
	// Exists reports whether the todo exists.
	Exists bool
	// Changed reports whether the status changed.
	Changed bool
}

// ActiveTodos is the console list of open and doing todos.
type ActiveTodos struct {
	Today       string
	IsTruncated bool
	Todos       []todo.Todo
}

// CompletedTodo is a done todo with its completion date and time in Taiwan.
type CompletedTodo struct {
	Todo          todo.Todo
	CompletedDate string
	CompletedTime string
}

// ListCompletedInput is the inclusive local date range of the completed list.
type ListCompletedInput struct {
	From string
	To   string
}

// InvalidRangeError describes why a completed-todo date range was refused; Message is shown as is.
type InvalidRangeError struct {
	Message string
}

// Error implements error.
func (err *InvalidRangeError) Error() string { return err.Message }
