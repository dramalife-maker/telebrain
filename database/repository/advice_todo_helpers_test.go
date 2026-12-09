package repository

import (
	"context"
	"strconv"
	"testing"

	"telebrain/application/todo/dto"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

// realTodo creates a todo and returns its id and its reference as the todo sink gives it.
func realTodo(ctx context.Context, t *testing.T, db *gorm.DB) (int64, string) {
	t.Helper()
	id, err := NewTodoRepository(db).Create(ctx, todo.Draft{Title: "待辦", At: adviceNow})
	if err != nil {
		t.Fatal(err)
	}
	return id, strconv.FormatInt(id, 10)
}
func itoa(id int64) string { return strconv.FormatInt(id, 10) }

// dtoUpdate is an update of a todo that sets its title and moves it to the advice.
func dtoUpdate(todoID int64, title *string, advice *int64) dto.UpdateTodoInput {
	return dto.UpdateTodoInput{ID: todoID, Title: title, Advice: todo.OptionalInt64{Set: true, Value: advice}}
}
