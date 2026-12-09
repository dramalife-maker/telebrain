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

// Handle validates the whole result of the patch against the stored todo and writes only the columns that change, in
// one repository transaction. Failures are the errors of package todo; a missing todo is todo.ErrNotFound.
func (command *UpdateTodo) Handle(ctx context.Context, input dto.UpdateTodoInput) error {
	_, err := command.repository.Update(ctx, input.ID, func(current todo.Todo) (*todo.Patch, error) {
		return command.buildPatch(current, input)
	})
	if errors.Is(err, todo.ErrTypeNotFound) {
		return todo.ErrUnknownType
	}
	if err != nil {
		return err
	}
	command.publisher.Publish(event.TopicTodos)
	return nil
}

// buildPatch is the pure part of an update: the fields of input that differ from current, and the fields derived from
// them. It always writes updated_at.
func (command *UpdateTodo) buildPatch(current todo.Todo, input dto.UpdateTodoInput) (*todo.Patch, error) {
	now := command.now()
	patch := todo.Patch{At: now}

	// 1. 有參數 patch 時先合併（上限錯誤優先）
	if input.Params != nil {
		merged, err := todo.MergeParams(current.Params, input.Params)
		if err != nil {
			return nil, err
		}
		params, err := todo.EncodeParams(merged)
		if err != nil {
			return nil, err
		}
		if !equalText(params, current.Params) {
			patch.Params = todo.OptionalString{Set: true, Value: params}
		}
	}

	// 2. 套用各欄位的 patch 並驗證
	if input.Title != nil {
		cleaned, err := todo.CleanTitle(*input.Title)
		if err != nil {
			return nil, err
		}
		if cleaned != current.Title {
			patch.Title = &cleaned
		}
	}
	if input.Content.Set {
		content := ""
		if input.Content.Value != nil {
			content = strings.TrimSpace(*input.Content.Value)
		}
		if content != current.Content {
			patch.Content = &content
		}
	}
	if input.TypeID.Set && !equalNumber(input.TypeID.Value, current.TypeID) {
		patch.TypeID = input.TypeID
	}
	startAt, err := patchedWhen(current.StartAt, input.StartAt)
	if err != nil {
		return nil, err
	}
	dueAt, err := patchedWhen(current.DueAt, input.DueAt)
	if err != nil {
		return nil, err
	}
	status := current.Status
	if input.Status != nil {
		if !todo.IsValidStatus(*input.Status) {
			return nil, todo.ErrInvalidStatus
		}
		status = *input.Status
	}
	if startAt != nil && dueAt != nil && startAt.After(*dueAt) {
		return nil, todo.ErrStartAfterDue
	}

	// 3. 衍生的欄位：變成 doing 補開始時間、完成時間
	startAt = todo.StartWhenBecomingDoing(current.Status, status, startAt, now)
	if !todo.EqualWhen(startAt, current.StartAt) {
		patch.StartAt = todo.OptionalWhen{Set: true, Value: startAt}
	}
	if !todo.EqualWhen(dueAt, current.DueAt) {
		patch.DueAt = todo.OptionalWhen{Set: true, Value: dueAt}
	}
	if status != current.Status {
		patch.Status = &status
	}
	patch.Completed = completedChange(current, status)
	patch.Advice = input.Advice
	return &patch, nil
}

// completedChange is what moving current to status does with completed_at: set on becoming done, cleared when it is
// set on a todo that is not done, otherwise left.
func completedChange(current todo.Todo, status string) todo.CompletedMode {
	switch {
	case status == todo.StatusDone && current.Status != todo.StatusDone:
		return todo.CompletedNow
	case status != todo.StatusDone && current.CompletedAt != nil:
		return todo.CompletedClear
	default:
		return todo.CompletedKeep
	}
}

func equalText(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func equalNumber(left, right *int64) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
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
	now := command.now()
	changed, err := command.repository.Update(ctx, id, func(current todo.Todo) (*todo.Patch, error) {
		if current.Status == status {
			return nil, nil
		}
		patch := todo.Patch{Status: &status, Completed: completedChange(current, status), At: now}
		if startAt := todo.StartWhenBecomingDoing(current.Status, status, current.StartAt, now); !todo.EqualWhen(startAt, current.StartAt) {
			patch.StartAt = todo.OptionalWhen{Set: true, Value: startAt}
		}
		return &patch, nil
	})
	if errors.Is(err, todo.ErrNotFound) {
		return dto.SetStatusResult{}, nil
	}
	if err != nil {
		return dto.SetStatusResult{Exists: true}, fmt.Errorf("set todo status: %w", err)
	}
	if changed {
		command.publisher.Publish(event.TopicTodos)
	}
	return dto.SetStatusResult{Exists: true, Changed: changed}, nil
}
