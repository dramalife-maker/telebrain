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
			SET result_json = json_set(result_json, '$.kind', 'track', '$.tracking', json(?)), track_next_remind_at = ?, updated_at = ?, owner_acted_at = ?
			WHERE id = ? AND json_valid(result_json) AND NOT `+isTracked+` AND `+openPredicate,
			string(encoded), stamp(remindAt), stamp(now), stamp(now), id)
		changed = result.RowsAffected == 1
		if result.Error != nil || !changed {
			return result.Error
		}
		return recordKindChange(tx, id, before, inbox.KindTrack, now)
	})
	return repository.actionResult(ctx, id, changed && err == nil, err)
}

// SaveTracking implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SaveTracking(ctx context.Context, id int64, tracking inbox.AdviceTracking, remindAt *time.Time, now time.Time) (bool, error) {
	encoded, err := json.Marshal(tracking)
	if err != nil {
		return false, fmt.Errorf("encode the tracking of advice %d: %w", id, err)
	}
	return repository.changed(ctx, `UPDATE inbox_advice_batches
		SET result_json = json_set(result_json, '$.tracking', json(?)), track_next_remind_at = COALESCE(?, track_next_remind_at), updated_at = ?
		WHERE id = ? AND `+isTracked+` AND `+openPredicate, string(encoded), optionalStamp(remindAt), stamp(now), id)
}

// SetTrackRemind implements inbox.AdviceRepository.
func (repository *InboxAdviceRepository) SetTrackRemind(ctx context.Context, id int64, remindAt time.Time, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE inbox_advice_batches SET track_next_remind_at = ?, updated_at = ?
		WHERE id = ? AND `+isTracked+` AND `+openPredicate, stamp(remindAt), stamp(now), id)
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
