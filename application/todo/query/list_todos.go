// Package query holds the todo read use cases.
package query

import (
	"context"
	"fmt"
	"time"

	"telebrain/application/todo/dto"
	"telebrain/domain/todo"

	"pkg/taipei"
)

const (
	// ActiveListLimit is how many open and doing todos the console list returns.
	ActiveListLimit = 500
	// StatusListLimit is how many todos the brain tools list.
	StatusListLimit = 50
	// CompletedListLimit is how many of the newest done todos the completed list reads before it filters by date.
	CompletedListLimit = 5000
	// MaxCompletedDays is the longest date range of the completed list.
	MaxCompletedDays = 42

	dateLayout        = "2006-01-02"
	completedTimeOnly = "15:04"
)

// DestinationProvider returns the name of the external todo destination, or nil.
type DestinationProvider interface {
	Handle(ctx context.Context) (*string, error)
}

// ListActiveTodos lists open and doing todos for the console.
type ListActiveTodos struct {
	repository  todo.Repository
	destination DestinationProvider
	now         func() time.Time
}

// NewListActiveTodos creates the query; now is time.Now in production.
func NewListActiveTodos(repository todo.Repository, destination DestinationProvider, now func() time.Time) *ListActiveTodos {
	return &ListActiveTodos{repository: repository, destination: destination, now: now}
}

// Handle returns the list with the date in Taiwan and the external destination.
func (query *ListActiveTodos) Handle(ctx context.Context) (dto.ActiveTodos, error) {
	destination, err := query.destination.Handle(ctx)
	if err != nil {
		return dto.ActiveTodos{}, err
	}
	todos, err := query.repository.ListActive(ctx, ActiveListLimit+1)
	if err != nil {
		return dto.ActiveTodos{}, fmt.Errorf("list active todos: %w", err)
	}
	isTruncated := len(todos) > ActiveListLimit
	if isTruncated {
		todos = todos[:ActiveListLimit]
	}
	return dto.ActiveTodos{
		Today:               taipei.In(query.now()).Format(dateLayout),
		ExternalDestination: destination, IsTruncated: isTruncated, Todos: todos,
	}, nil
}

// ListTodosByStatus lists todos for the brain tools.
type ListTodosByStatus struct {
	repository todo.Repository
}

// NewListTodosByStatus creates the query.
func NewListTodosByStatus(repository todo.Repository) *ListTodosByStatus {
	return &ListTodosByStatus{repository: repository}
}

// Handle lists the active todos when status is "active", every todo when it is "all", else the todos with that status.
func (query *ListTodosByStatus) Handle(ctx context.Context, status string) ([]todo.Todo, error) {
	var (
		todos []todo.Todo
		err   error
	)
	switch status {
	case "active":
		todos, err = query.repository.ListActive(ctx, StatusListLimit)
	case "all":
		todos, err = query.repository.ListByStatus(ctx, "", StatusListLimit)
	default:
		todos, err = query.repository.ListByStatus(ctx, status, StatusListLimit)
	}
	if err != nil {
		return nil, fmt.Errorf("list todos: %w", err)
	}
	return todos, nil
}

// GetTodo reads one todo.
type GetTodo struct {
	repository todo.Repository
}

// NewGetTodo creates the query.
func NewGetTodo(repository todo.Repository) *GetTodo {
	return &GetTodo{repository: repository}
}

// Handle returns the todo, or todo.ErrNotFound.
func (query *GetTodo) Handle(ctx context.Context, id int64) (todo.Todo, error) {
	return query.repository.Get(ctx, id)
}

// ListCompletedTodos lists done todos completed within a local date range.
type ListCompletedTodos struct {
	repository todo.Repository
}

// NewListCompletedTodos creates the query.
func NewListCompletedTodos(repository todo.Repository) *ListCompletedTodos {
	return &ListCompletedTodos{repository: repository}
}

// Handle validates the range (at most 42 days) and returns the todos completed inside it, newest first.
// A refused range is *dto.InvalidRangeError.
func (query *ListCompletedTodos) Handle(ctx context.Context, input dto.ListCompletedInput) ([]dto.CompletedTodo, error) {
	// 1. 驗證範圍
	from, err := time.Parse(dateLayout, input.From)
	if err != nil {
		return nil, &dto.InvalidRangeError{Message: "from 須為 YYYY-MM-DD"}
	}
	to, err := time.Parse(dateLayout, input.To)
	if err != nil {
		return nil, &dto.InvalidRangeError{Message: "to 須為 YYYY-MM-DD"}
	}
	if from.After(to) {
		return nil, &dto.InvalidRangeError{Message: "from 不可晚於 to"}
	}
	if int(to.Sub(from).Hours()/24)+1 > MaxCompletedDays {
		return nil, &dto.InvalidRangeError{Message: fmt.Sprintf("日期範圍不可超過 %d 天", MaxCompletedDays)}
	}

	// 2. 取出已完成並依本地日期篩選
	rows, err := query.repository.ListDoneWithCompletedAt(ctx, CompletedListLimit)
	if err != nil {
		return nil, fmt.Errorf("list completed todos: %w", err)
	}
	completed := make([]dto.CompletedTodo, 0, len(rows))
	for _, row := range rows {
		if row.CompletedAt == nil {
			continue
		}
		local := taipei.In(*row.CompletedAt)
		date, _ := time.Parse(dateLayout, local.Format(dateLayout))
		if date.Before(from) || date.After(to) {
			continue
		}
		completed = append(completed, dto.CompletedTodo{
			Todo: row, CompletedDate: local.Format(dateLayout), CompletedTime: local.Format(completedTimeOnly),
		})
	}
	return completed, nil
}
