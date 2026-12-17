package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// isTracked is 1 for a batch whose readable result_json has kind track and 0 otherwise, never NULL.
const isTracked = `coalesce(CASE WHEN json_valid(result_json) THEN json_extract(result_json, '$.kind') = 'track' END, 0)`

// startTracked makes a batch tracked, binding the tracking and the next reminder; mayStartTracking holds for a batch it
// may run on: open, readable, of another kind and without a linked todo.
const (
	startTracked     = `result_json = json_set(result_json, '$.kind', 'track', '$.tracking', json(?)), track_next_remind_at = ?`
	mayStartTracking = `json_valid(result_json) AND NOT ` + isTracked + ` AND ` + openPredicate + ` AND NOT ` + hasLinkedTodo
)

// StartTracking implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) StartTracking(ctx context.Context, id int64, tracking inbox.AdviceTracking, remindAt time.Time, now time.Time) error {
	encoded, err := json.Marshal(tracking)
	if err != nil {
		return fmt.Errorf("encode the tracking of advice %d: %w", id, err)
	}
	changed := false
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := kindIn(tx, id)
		if err != nil {
			return err
		}
		result := tx.Exec(`UPDATE inbox_advice_batches
			SET `+startTracked+`, updated_at = ?, owner_acted_at = ?
			WHERE id = ? AND `+mayStartTracking, string(encoded), stamp(remindAt), stamp(now), stamp(now), id)
		changed = result.RowsAffected == 1
		if result.Error != nil {
			return result.Error
		}
		if !changed {
			return refusedForTodo(tx, id)
		}
		return recordKindChange(tx, id, before, inbox.KindTrack, now)
	})
	return repository.actionResult(ctx, id, changed && err == nil, err)
}

// refusedForTodo is inbox.ErrAdviceHasTodo when the open advice of another kind has a linked todo, else nil.
func refusedForTodo(tx *gorm.DB, id int64) error {
	var linked int64
	if err := tx.Raw(`SELECT count(*) FROM inbox_advice_batches WHERE id = ? AND NOT `+isTracked+` AND `+openPredicate+` AND `+hasLinkedTodo, id).Scan(&linked).Error; err != nil {
		return fmt.Errorf("read the todos of advice %d: %w", id, err)
	}
	if linked > 0 {
		return inbox.ErrAdviceHasTodo
	}
	return nil
}

// SaveTracking implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SaveTracking(ctx context.Context, id int64, tracking inbox.AdviceTracking, remindAt *time.Time, now time.Time) (bool, error) {
	result := `json_set(result_json, '$.tracking.waiting_on', ?, '$.tracking.waiting_for', ?, '$.tracking.due_date', ?)`
	arguments := []any{tracking.WaitingOn, tracking.WaitingFor, tracking.DueDate}
	if tracking.DueDate == "" {
		result = `json_remove(json_set(result_json, '$.tracking.waiting_on', ?, '$.tracking.waiting_for', ?), '$.tracking.due_date')`
		arguments = arguments[:2]
	}
	return repository.changed(ctx, `UPDATE inbox_advice_batches
		SET result_json = `+result+`, track_next_remind_at = COALESCE(?, track_next_remind_at), updated_at = ?
		WHERE id = ? AND `+isTracked+` AND `+openPredicate, append(arguments, optionalStamp(remindAt), stamp(now), id)...)
}

// SetTrackRemind implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SetTrackRemind(ctx context.Context, id int64, remindAt time.Time, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches SET track_next_remind_at = ?, updated_at = ?
		WHERE id = ? AND `+isTracked+` AND `+openPredicate, stamp(remindAt), stamp(now), id)
}

// PostponeTrackRemind implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) PostponeTrackRemind(ctx context.Context, id int64, until time.Time, now time.Time) error {
	_, err := repository.changed(ctx, `UPDATE inbox_advice_batches SET track_next_remind_at = ?, updated_at = ?
		WHERE id = ? AND `+isTracked+` AND `+openPredicate+` AND (track_next_remind_at IS NULL OR track_next_remind_at < ?)`,
		stamp(until), stamp(now), id, stamp(until))
	return err
}

// DueTrackReminders implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) DueTrackReminders(ctx context.Context, now time.Time, limit int) ([]inbox.AdviceBatch, error) {
	return repository.list(ctx, `SELECT * FROM inbox_advice_batches
		WHERE track_next_remind_at IS NOT NULL AND track_next_remind_at <= ? AND `+isTracked+` AND `+openPredicate+`
		ORDER BY track_next_remind_at, id LIMIT ?`, stamp(now), limit)
}

// OwnedInbound implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) OwnedInbound(ctx context.Context, id int64) ([]inbox.SourceRef, error) {
	var rows []struct {
		SourceChatID    int64
		SourceThreadKey string
		SourceMessageID int64
	}
	if err := repository.db.WithContext(ctx).Raw(`SELECT source_chat_id, source_thread_key, source_message_id FROM inbox_advice_inputs
		WHERE batch_id = ? ORDER BY source_message_id`, id).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the inputs of advice %d: %w", id, err)
	}
	refs := make([]inbox.SourceRef, 0, len(rows))
	for _, row := range rows {
		refs = append(refs, inbox.SourceRef{ChatID: row.SourceChatID, ThreadKey: row.SourceThreadKey, MessageID: row.SourceMessageID})
	}
	return refs, nil
}
