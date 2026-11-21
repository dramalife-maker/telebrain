package todosync_test

import (
	"strconv"

	"telebrain/domain/todo"
)

func itoa(value int64) string { return strconv.FormatInt(value, 10) }

func todoRow(title string) todo.Todo { return todo.Todo{Title: title, Status: todo.StatusOpen} }
