package repository

import (
	"fmt"
	"strconv"
	"time"

	"telebrain/domain/inbox"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

// The statements that keep an advice in step with its todo. todo_ref is the todo id as decimal text; each statement
// must start with UPDATE inbox_advice_batches, which the write observer reads the table from. All of them run inside
// the transaction of the change they follow.

// setResultKind sets the kind, bound once, in a readable result_json and leaves any other as it is.
const setResultKind = `result_json = CASE WHEN json_valid(result_json) THEN json_set(result_json, '$.kind', ?) ELSE result_json END`

// linkAdviceTodo records the todo of an open advice that has none, makes it an action, and resolves it when that todo
// is already closed; linked is false when the advice takes no todo.
func linkAdviceTodo(tx *gorm.DB, adviceID int64, todoRef string, now time.Time) (linked bool, err error) {
	result := tx.Exec(`UPDATE inbox_advice_batches SET todo_ref = ?, `+setResultKind+`, updated_at = ?
		WHERE id = ? AND `+openPredicate+` AND todo_ref IS NULL`, todoRef, inbox.KindAction, stamp(now), adviceID)
	if result.Error != nil {
		return false, fmt.Errorf("record the todo of advice %d: %w", adviceID, result.Error)
	}
	if result.RowsAffected != 1 {
		return false, nil
	}
	return true, resolveIfTodoClosed(tx, todoRef, now)
}

// resolveAdviceOfTodo ends the open advice of the todo reference as resolved by it.
func resolveAdviceOfTodo(tx *gorm.DB, todoRef string, now time.Time) error {
	at := stamp(now)
	if err := tx.Exec(`UPDATE inbox_advice_batches SET resolved_at = ?, resolved_by = 'todo', updated_at = ?
		WHERE todo_ref = ? AND `+openPredicate, at, at, todoRef).Error; err != nil {
		return fmt.Errorf("resolve the advice of todo %s: %w", todoRef, err)
	}
	return nil
}

// reopenAdviceOfTodo opens the advice the todo resolved again; dismissed ones and other resolutions stay.
func reopenAdviceOfTodo(tx *gorm.DB, todoRef string, now time.Time) error {
	if err := tx.Exec(`UPDATE inbox_advice_batches SET resolved_at = NULL, resolved_by = NULL, updated_at = ?
		WHERE todo_ref = ? AND resolved_by = 'todo' AND dismissed_at IS NULL AND status = 'sent'`, stamp(now), todoRef).Error; err != nil {
		return fmt.Errorf("reopen the advice of todo %s: %w", todoRef, err)
	}
	return nil
}

// resolveIfTodoClosed resolves the advice of a todo that is already done or cancelled; a reference that is not a todo
// id matches no todo.
func resolveIfTodoClosed(tx *gorm.DB, todoRef string, now time.Time) error {
	id, err := strconv.ParseInt(todoRef, 10, 64)
	if err != nil {
		return nil
	}
	var statuses []string
	if err := tx.Raw("SELECT status FROM todos WHERE id = ?", id).Scan(&statuses).Error; err != nil {
		return fmt.Errorf("read the status of todo %d: %w", id, err)
	}
	if len(statuses) == 0 || !todo.IsClosedStatus(statuses[0]) {
		return nil
	}
	return resolveAdviceOfTodo(tx, todoRef, now)
}

// followTodoStatus moves the advice of the todo when its status goes between closed and not closed.
func followTodoStatus(tx *gorm.DB, todoID int64, from, to string, now time.Time) error {
	wasClosed, isClosed := todo.IsClosedStatus(from), todo.IsClosedStatus(to)
	switch {
	case wasClosed == isClosed:
		return nil
	case isClosed:
		return resolveAdviceOfTodo(tx, strconv.FormatInt(todoID, 10), now)
	default:
		return reopenAdviceOfTodo(tx, strconv.FormatInt(todoID, 10), now)
	}
}
