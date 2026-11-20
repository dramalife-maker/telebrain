// Package dto holds the inputs and results of the todo type use cases.
package dto

import "telebrain/domain/todo"

// UpdateTodoTypeInput is a partial update of a todo type; nil fields are left alone.
type UpdateTodoTypeInput struct {
	ID          int64
	Name        *string
	SortOrder   *int64
	ConnectorID todo.OptionalInt64
	Instruction *string
}
