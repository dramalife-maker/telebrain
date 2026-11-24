package command

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"telebrain/application/todo/dto"
	"telebrain/domain/event"
	"telebrain/domain/todo"
)

// UpdateTodo applies a partial update to a todo.
type UpdateTodo struct {
	repository todo.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewUpdateTodo creates the command; now is time.Now in production.
func NewUpdateTodo(repository todo.Repository, publisher event.Publisher, now func() time.Time) *UpdateTodo {
	return &UpdateTodo{repository: repository, publisher: publisher, now: now}
}

// Handle validates the whole result of the patch before writing anything.
// Failures are the errors of package todo; a missing todo is todo.ErrNotFound.
func (command *UpdateTodo) Handle(ctx context.Context, input dto.UpdateTodoInput) error {
	// 1. 讀取現況；有參數 patch 時先合併（上限錯誤優先）
	current, err := command.repository.Get(ctx, input.ID)
	if err != nil {
		return err
	}
	var params *string
	if input.Params != nil {
		merged, err := todo.MergeParams(current.Params, input.Params)
		if err != nil {
			return err
		}
		if params, err = todo.EncodeParams(merged); err != nil {
			return err
		}
	}

	// 2. 套用各欄位的 patch 並驗證
	replacement, err := command.buildReplacement(ctx, current, input)
	if err != nil {
		return err
	}
	replacement.ReplaceParams = input.Params != nil
	replacement.Params = params

	// 3. 寫入並發布
	if err := command.repository.Replace(ctx, input.ID, replacement); err != nil {
		if errors.Is(err, todo.ErrNotFound) {
			return err
		}
		return fmt.Errorf("update todo: %w", err)
	}
	command.publisher.Publish(event.TopicTodos)
	return nil
}

func (command *UpdateTodo) buildReplacement(ctx context.Context, current todo.Todo, input dto.UpdateTodoInput) (todo.Replacement, error) {
	title := current.Title
	if input.Title != nil {
		cleaned, err := todo.CleanTitle(*input.Title)
		if err != nil {
			return todo.Replacement{}, err
		}
		title = cleaned
	}
	content := current.Content
	if input.Content.Set {
		content = ""
		if input.Content.Value != nil {
			content = strings.TrimSpace(*input.Content.Value)
		}
	}
	typeID := current.TypeID
	if input.TypeID.Set {
		typeID = input.TypeID.Value
	}
	startAt, err := patchedWhen(current.StartAt, input.StartAt)
	if err != nil {
		return todo.Replacement{}, err
	}
	dueAt, err := patchedWhen(current.DueAt, input.DueAt)
	if err != nil {
		return todo.Replacement{}, err
	}
	status := current.Status
	if input.Status != nil {
		if !todo.IsValidStatus(*input.Status) {
			return todo.Replacement{}, todo.ErrInvalidStatus
		}
		status = *input.Status
	}
	if startAt != nil && dueAt != nil && startAt.After(*dueAt) {
		return todo.Replacement{}, todo.ErrStartAfterDue
	}
	startAt = todo.StartWhenBecomingDoing(current.Status, status, startAt, command.now())
	if typeID != nil {
		if err := requireType(ctx, command.repository, *typeID); err != nil {
			return todo.Replacement{}, err
		}
	}
	mode := todo.CompletedClear
	switch {
	case status == todo.StatusDone && current.Status == todo.StatusDone:
		mode = todo.CompletedKeep
	case status == todo.StatusDone:
		mode = todo.CompletedNow
	}
	return todo.Replacement{
		Title: title, Content: content, TypeID: typeID, StartAt: startAt, DueAt: dueAt, Status: status, CompletedMode: mode, At: command.now(),
	}, nil
}

// patchedWhen applies an optional start or due patch to the stored value.
func patchedWhen(current *todo.When, patch todo.OptionalString) (*todo.When, error) {
	if !patch.Set {
		return current, nil
	}
	return todo.NormalizeWhen(patch.Value)
}

// SetTodoStatus changes only the status of a todo.
type SetTodoStatus struct {
	repository todo.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewSetTodoStatus creates the command; now is time.Now in production.
func NewSetTodoStatus(repository todo.Repository, publisher event.Publisher, now func() time.Time) *SetTodoStatus {
	return &SetTodoStatus{repository: repository, publisher: publisher, now: now}
}

// Handle reports whether the todo exists and whether its status changed; the todos topic is published only on a change.
func (command *SetTodoStatus) Handle(ctx context.Context, id int64, status string) (dto.SetStatusResult, error) {
	if !todo.IsValidStatus(status) {
		return dto.SetStatusResult{}, todo.ErrInvalidStatus
	}
	current, err := command.repository.Get(ctx, id)
	if errors.Is(err, todo.ErrNotFound) {
		return dto.SetStatusResult{}, nil
	}
	if err != nil {
		return dto.SetStatusResult{}, err
	}
	if current.Status == status {
		return dto.SetStatusResult{Exists: true}, nil
	}

	startAt := todo.StartWhenBecomingDoing(current.Status, status, current.StartAt, command.now())
	changed, err := command.repository.SetStatus(ctx, id, status, startAt, command.now())
	if err != nil {
		return dto.SetStatusResult{Exists: true}, fmt.Errorf("set todo status: %w", err)
	}
	if changed {
		command.publisher.Publish(event.TopicTodos)
	}
	return dto.SetStatusResult{Exists: true, Changed: changed}, nil
}
