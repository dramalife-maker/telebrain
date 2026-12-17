package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"telebrain/domain/inbox"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

// The statements that keep an advice in step with its todos, which inbox_advice_todos links: an advice has any number
// of todos, a todo at most one advice. inbox_advice_batches.todo_ref is the latest linked todo, kept for display and
// never read to decide anything. Each statement that changes an advice must start with UPDATE inbox_advice_batches,
// which the write observer reads the table from. All of them run inside the transaction of the change they follow.

// setResultKind sets the kind, bound once and never track, in a readable result_json, leaving any other as it is, and
// clears the next tracking reminder; a stored tracking stays, read only while the kind is track.
const setResultKind = `result_json = CASE WHEN json_valid(result_json) THEN json_set(result_json, '$.kind', ?) ELSE result_json END,
	track_next_remind_at = NULL`

// closedTodoStatuses lists the statuses todo.IsClosedStatus accepts, as an SQL list.
const closedTodoStatuses = `('` + todo.StatusDone + `', '` + todo.StatusCancelled + `')`

const (
	adviceHasLink       = `EXISTS (SELECT 1 FROM inbox_advice_todos WHERE advice_id = ?)`
	adviceHasOpenTodo   = `EXISTS (SELECT 1 FROM inbox_advice_todos l JOIN todos t ON t.id = l.todo_id WHERE l.advice_id = ? AND t.status NOT IN ` + closedTodoStatuses + `)`
	latestLinkedTodoRef = `(SELECT CAST(max(todo_id) AS TEXT) FROM inbox_advice_todos WHERE advice_id = ?)`
)

// recomputeAdvice brings the advice in step with its links: todo_ref names the latest linked todo; an open advice whose
// links are all closed is resolved by the todos; an advice they resolved opens again when it has no link or a link that
// is not closed. Either change leaves no tracking reminder. A dismissed advice and one that was resolved otherwise keep their state.
func recomputeAdvice(tx *gorm.DB, adviceID int64, now time.Time) error {
	at := stamp(now)
	steps := []struct {
		name      string
		statement string
		arguments []any
	}{
		{"remember the latest todo of", `UPDATE inbox_advice_batches SET todo_ref = ` + latestLinkedTodoRef + `
			WHERE id = ? AND todo_ref IS NOT ` + latestLinkedTodoRef, []any{adviceID, adviceID, adviceID}},
		{"resolve", `UPDATE inbox_advice_batches SET resolved_at = ?, resolved_by = 'todo', track_next_remind_at = NULL, updated_at = ?
			WHERE id = ? AND ` + openPredicate + ` AND ` + adviceHasLink + ` AND NOT ` + adviceHasOpenTodo, []any{at, at, adviceID, adviceID, adviceID}},
		{"reopen", `UPDATE inbox_advice_batches SET resolved_at = NULL, resolved_by = NULL, track_next_remind_at = NULL, updated_at = ?
			WHERE id = ? AND resolved_by = 'todo' AND dismissed_at IS NULL AND status = 'sent'
			AND (NOT ` + adviceHasLink + ` OR ` + adviceHasOpenTodo + `)`, []any{at, adviceID, adviceID, adviceID}},
	}
	for _, step := range steps {
		if err := tx.Exec(step.statement, step.arguments...).Error; err != nil {
			return fmt.Errorf("%s advice %d: %w", step.name, adviceID, err)
		}
	}
	return nil
}

// linkAdviceTodo links the todo to the advice, taking it from the advice it had, and brings both in step. The first
// todo of an open advice makes it an action. With firstOnly the advice takes the todo only while it is open and has no
// todo, and linked is false otherwise; without it any advice takes the todo, however many it has, and keeps its own
// state.
func linkAdviceTodo(tx *gorm.DB, adviceID, todoID int64, firstOnly bool, now time.Time) (linked bool, err error) {
	if firstOnly {
		var takes int64
		if err := tx.Raw(`SELECT count(*) FROM inbox_advice_batches WHERE id = ? AND `+openPredicate+` AND NOT `+adviceHasLink, adviceID, adviceID).Scan(&takes).Error; err != nil {
			return false, fmt.Errorf("read advice %d: %w", adviceID, err)
		}
		if takes == 0 {
			return false, nil
		}
	}
	previous, err := adviceOfTodo(tx, todoID)
	if err != nil {
		return false, err
	}
	var existing int64
	if err := tx.Raw(`SELECT count(*) FROM inbox_advice_todos WHERE advice_id = ?`, adviceID).Scan(&existing).Error; err != nil {
		return false, fmt.Errorf("count the todos of advice %d: %w", adviceID, err)
	}
	if previous != adviceID {
		if err := tx.Exec(`DELETE FROM inbox_advice_todos WHERE todo_id = ?`, todoID).Error; err != nil {
			return false, fmt.Errorf("move todo %d: %w", todoID, err)
		}
		if err := tx.Exec(`INSERT INTO inbox_advice_todos (advice_id, todo_id, created_at) VALUES (?, ?, ?)`, adviceID, todoID, stamp(now)).Error; err != nil {
			return false, fmt.Errorf("link todo %d to advice %d: %w", todoID, adviceID, err)
		}
	}
	if existing == 0 {
		if err := tx.Exec(`UPDATE inbox_advice_batches SET `+setResultKind+`, updated_at = ? WHERE id = ? AND `+openPredicate,
			inbox.KindAction, stamp(now), adviceID).Error; err != nil {
			return false, fmt.Errorf("make advice %d an action: %w", adviceID, err)
		}
	}
	if err := recomputeAdvice(tx, adviceID, now); err != nil {
		return false, err
	}
	if previous != 0 && previous != adviceID {
		return true, recomputeAdvice(tx, previous, now)
	}
	return true, nil
}

// unlinkTodo takes the todo from its advice, if it has one, and brings that advice in step.
func unlinkTodo(tx *gorm.DB, todoID int64, now time.Time) error {
	previous, err := adviceOfTodo(tx, todoID)
	if err != nil || previous == 0 {
		return err
	}
	if err := tx.Exec(`DELETE FROM inbox_advice_todos WHERE todo_id = ?`, todoID).Error; err != nil {
		return fmt.Errorf("unlink todo %d: %w", todoID, err)
	}
	return recomputeAdvice(tx, previous, now)
}

// AdviceIDsOfTodo implements inbox.TodoAdvice.
func (repository *InboxAdviceRepository) AdviceIDsOfTodo(ctx context.Context, todoID int64) ([]int64, error) {
	var ids []int64
	if err := repository.db.WithContext(ctx).Raw(`SELECT advice_id FROM inbox_advice_todos WHERE todo_id = ? ORDER BY advice_id`, todoID).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("read the advice of todo %d: %w", todoID, err)
	}
	return ids, nil
}

// adviceOfTodo is the advice the todo is linked to; 0 when it has none.
func adviceOfTodo(tx *gorm.DB, todoID int64) (int64, error) {
	var advices []int64
	if err := tx.Raw(`SELECT advice_id FROM inbox_advice_todos WHERE todo_id = ?`, todoID).Scan(&advices).Error; err != nil {
		return 0, fmt.Errorf("read the advice of todo %d: %w", todoID, err)
	}
	if len(advices) == 0 {
		return 0, nil
	}
	return advices[0], nil
}

// followTodoStatus brings the advice of the todo in step when its status goes between closed and not closed.
func followTodoStatus(tx *gorm.DB, todoID int64, from, to string, now time.Time) error {
	if todo.IsClosedStatus(from) == todo.IsClosedStatus(to) {
		return nil
	}
	adviceID, err := adviceOfTodo(tx, todoID)
	if err != nil || adviceID == 0 {
		return err
	}
	return recomputeAdvice(tx, adviceID, now)
}

// todoIDOf reads the reference of a todo as its id; a reference may start with #.
func todoIDOf(reference string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimLeft(strings.TrimSpace(reference), "#"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("todo reference %q is not a todo id", reference)
	}
	return id, nil
}
