package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// matchesState holds while a batch is in the state whose stateArguments it binds: the kind, and of a tracked batch also
// waiting_on, waiting_for, due_date and since.
const matchesState = `coalesce(CASE WHEN json_valid(result_json) AND json_extract(result_json, '$.kind') IN ('fyi', 'track') THEN json_extract(result_json, '$.kind') END, 'action') = ?
	AND (? <> 'track' OR (coalesce(CASE WHEN json_valid(result_json) THEN json_extract(result_json, '$.tracking.waiting_on') END, '') = ?
		AND coalesce(CASE WHEN json_valid(result_json) THEN json_extract(result_json, '$.tracking.waiting_for') END, '') = ?
		AND coalesce(CASE WHEN json_valid(result_json) THEN json_extract(result_json, '$.tracking.due_date') END, '') = ?
		AND coalesce(CASE WHEN json_valid(result_json) THEN json_extract(result_json, '$.tracking.since') END, '') = ?))`

// hasLinkedTodo holds for a batch a todo is linked to.
const hasLinkedTodo = `EXISTS (SELECT 1 FROM inbox_advice_todos WHERE advice_id = inbox_advice_batches.id)`

func stateArguments(state inbox.AdviceState) []any {
	kind := state.Kind
	if kind == "" {
		kind = inbox.KindAction
	}
	return []any{kind, kind, state.WaitingOn, state.WaitingFor, state.DueDate, state.Since}
}

// giveBackReeval returns the reserved re-evaluation attempt and makes the batch due again.
const giveBackReeval = `reeval_attempts = max(reeval_attempts - 1, 0), reeval_next_attempt_at = NULL, updated_at = ?`

// ReleaseStaleReeval implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) ReleaseStaleReeval(ctx context.Context, id int64, state inbox.AdviceState, now time.Time) error {
	arguments := append([]any{stamp(now), id}, stateArguments(state)...)
	_, err := repository.changed(ctx, `UPDATE inbox_advice_batches SET `+giveBackReeval+`
		WHERE id = ? AND `+openPredicate+` AND NOT (`+matchesState+`)`, arguments...)
	return err
}

// CommitCounterpart implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) CommitCounterpart(ctx context.Context, id int64, commit inbox.CounterpartCommit, now time.Time) (bool, error) {
	at := stamp(now)
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var results []string
		if err := tx.Raw(`SELECT result_json FROM inbox_advice_batches WHERE id = ? AND `+isTracked+` AND `+openPredicate+` AND `+matchesState,
			append([]any{id}, stateArguments(commit.State)...)...).Scan(&results).Error; err != nil {
			return fmt.Errorf("read the tracking of advice %d: %w", id, err)
		}
		if len(results) == 0 {
			return errNoRow
		}
		tracking := inbox.StoredTracking(&results[0])
		if tracking == nil {
			return errNoRow
		}
		seen, err := json.Marshal(tracking.WithSeen(commit.Seen...).Seen)
		if err != nil {
			return fmt.Errorf("encode the seen records of advice %d: %w", id, err)
		}
		switch {
		case commit.Resolved:
			if err := tx.Exec(`UPDATE inbox_advice_batches SET `+resolveByReeval+`, updated_at = ? WHERE id = ?`, at, at, at, id).Error; err != nil {
				return fmt.Errorf("resolve advice %d: %w", id, err)
			}
		case commit.Change != nil:
			content, arguments := contentWrite(*commit.Change)
			if err := tx.Exec(`UPDATE inbox_advice_batches SET `+content+`, updated_at = ? WHERE id = ?`, append(arguments, at, id)...).Error; err != nil {
				return fmt.Errorf("write the content of advice %d: %w", id, err)
			}
		}
		// seen is written after the content, which carries the tracking of the start of the evaluation
		if err := tx.Exec(`UPDATE inbox_advice_batches SET result_json = json_set(result_json, '$.tracking.seen', json(?)), updated_at = ? WHERE id = ?`,
			string(seen), at, id).Error; err != nil {
			return fmt.Errorf("record the seen records of advice %d: %w", id, err)
		}
		if commit.Change == nil {
			return nil
		}
		return followAdvice(tx, id, now)
	})
	if errors.Is(err, errNoRow) {
		return false, nil
	}
	return err == nil, err
}
