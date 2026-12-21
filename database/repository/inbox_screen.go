package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

var _ inbox.ScreenRepository = (*InboxAdviceRepository)(nil)

// ListScreenVerdicts implements inbox.ScreenRepository.
func (repository *InboxAdviceRepository) ListScreenVerdicts(ctx context.Context, since time.Time) (map[inbox.ScreenKey]bool, error) {
	var rows []struct {
		ChatID    int64
		MessageID int64
		Relevant  bool
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT chat_id, message_id, relevant FROM inbox_screen_verdicts WHERE judged_at >= ?`, stamp(since)).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list the screening verdicts: %w", err)
	}
	verdicts := make(map[inbox.ScreenKey]bool, len(rows))
	for _, row := range rows {
		verdicts[inbox.ScreenKey{ChatID: row.ChatID, MessageID: row.MessageID}] = row.Relevant
	}
	return verdicts, nil
}

// RecordScreenVerdicts implements inbox.ScreenRepository.
func (repository *InboxAdviceRepository) RecordScreenVerdicts(ctx context.Context, verdicts []inbox.ScreenVerdict, at time.Time) error {
	if len(verdicts) == 0 {
		return nil
	}
	judged := stamp(at)
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, verdict := range verdicts {
			err := tx.Exec(`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (?, ?, ?, ?)
				ON CONFLICT (chat_id, message_id) DO NOTHING`, verdict.Key.ChatID, verdict.Key.MessageID, verdict.Relevant, judged).Error
			if err != nil {
				return fmt.Errorf("record the screening verdict of message %d in chat %d: %w", verdict.Key.MessageID, verdict.Key.ChatID, err)
			}
		}
		return nil
	})
}

// PruneScreenVerdicts implements inbox.ScreenRepository.
func (repository *InboxAdviceRepository) PruneScreenVerdicts(ctx context.Context, before time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`DELETE FROM inbox_screen_verdicts WHERE judged_at < ?`, stamp(before))
	if result.Error != nil {
		return 0, fmt.Errorf("prune the screening verdicts: %w", result.Error)
	}
	return result.RowsAffected, nil
}
