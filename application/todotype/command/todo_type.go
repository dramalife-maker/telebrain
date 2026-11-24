// Package command holds the todo type write use cases.
package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"telebrain/application/todotype/dto"
	"telebrain/domain/event"
	"telebrain/domain/todo"
)

// CreateTodoType adds a todo type.
type CreateTodoType struct {
	repository todo.TypeRepository
	publisher  event.Publisher
}

// NewCreateTodoType creates the command.
func NewCreateTodoType(repository todo.TypeRepository, publisher event.Publisher) *CreateTodoType {
	return &CreateTodoType{repository: repository, publisher: publisher}
}

// Handle validates the name, appends the type and returns its id.
// Failures are todo.ErrTypeEmpty, todo.ErrTypeTooLong and todo.ErrTypeDuplicate.
func (command *CreateTodoType) Handle(ctx context.Context, name string) (int64, error) {
	cleaned, err := todo.CleanTypeName(name)
	if err != nil {
		return 0, err
	}
	id, err := command.repository.Add(ctx, cleaned)
	if err != nil {
		if errors.Is(err, todo.ErrTypeDuplicate) {
			return 0, err
		}
		return 0, fmt.Errorf("add todo type: %w", err)
	}
	command.publisher.Publish(event.TopicTodos)
	return id, nil
}

// UpdateTodoType applies a partial update to a todo type.
type UpdateTodoType struct {
	repository todo.TypeRepository
	publisher  event.Publisher
}

// NewUpdateTodoType creates the command.
func NewUpdateTodoType(repository todo.TypeRepository, publisher event.Publisher) *UpdateTodoType {
	return &UpdateTodoType{repository: repository, publisher: publisher}
}

// Handle validates every field before writing, then applies name, sort order and connector together and the instruction after;
// the todos topic is published once after the writes.
// Failures are the type errors of package todo.
func (command *UpdateTodoType) Handle(ctx context.Context, input dto.UpdateTodoTypeInput) error {
	// 1. 驗證所有欄位
	update := todo.TypeUpdate{SortOrder: input.SortOrder, ConnectorID: input.ConnectorID}
	if input.Name != nil {
		cleaned, err := todo.CleanTypeName(*input.Name)
		if err != nil {
			return err
		}
		update.Name = &cleaned
	}
	if input.Instruction != nil {
		if err := todo.CheckInstruction(*input.Instruction); err != nil {
			return err
		}
	}

	// 2. 寫入
	if update.Name != nil || update.SortOrder != nil || update.ConnectorID.Set {
		if err := command.repository.Update(ctx, input.ID, update); err != nil {
			return wrapTypeError("update todo type", err)
		}
	}
	if input.Instruction != nil {
		if err := command.repository.SetInstruction(ctx, input.ID, *input.Instruction); err != nil {
			return wrapTypeError("set todo type instruction", err)
		}
	}

	// 3. 發布
	command.publisher.Publish(event.TopicTodos)
	return nil
}

// DeleteTodoType removes a todo type.
type DeleteTodoType struct {
	repository todo.TypeRepository
	publisher  event.Publisher
	now        func() time.Time
}

// NewDeleteTodoType creates the command; now is time.Now in production.
func NewDeleteTodoType(repository todo.TypeRepository, publisher event.Publisher, now func() time.Time) *DeleteTodoType {
	return &DeleteTodoType{repository: repository, publisher: publisher, now: now}
}

// Handle removes the type and returns how many todos lost it; a missing type is todo.ErrTypeNotFound.
func (command *DeleteTodoType) Handle(ctx context.Context, id int64) (int64, error) {
	cleared, err := command.repository.Delete(ctx, id, command.now())
	if err != nil {
		return 0, wrapTypeError("delete todo type", err)
	}
	command.publisher.Publish(event.TopicTodos)
	return cleared, nil
}

// wrapTypeError passes the type errors of package todo through and wraps anything else.
func wrapTypeError(action string, err error) error {
	for _, known := range []error{todo.ErrTypeNotFound, todo.ErrTypeDuplicate, todo.ErrUnknownConnector, todo.ErrTypeEmpty, todo.ErrTypeTooLong} {
		if errors.Is(err, known) {
			return err
		}
	}
	return fmt.Errorf("%s: %w", action, err)
}
