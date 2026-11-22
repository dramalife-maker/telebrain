package repository

import (
	"context"
	"fmt"

	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// InboxCandidateRepository reads the inbox_candidates table.
type InboxCandidateRepository struct {
	db *gorm.DB
}

var _ inbox.ProcessedRepository = (*InboxCandidateRepository)(nil)

// NewInboxCandidateRepository creates the repository on db.
func NewInboxCandidateRepository(db *gorm.DB) *InboxCandidateRepository {
	return &InboxCandidateRepository{db: db}
}

// ListProcessed returns the messages whose candidate was captured or dismissed.
func (repository *InboxCandidateRepository) ListProcessed(ctx context.Context) (inbox.ProcessedSet, error) {
	rows, err := repository.db.WithContext(ctx).
		Raw("SELECT chat_id, thread_key, message_id FROM inbox_candidates WHERE status IN ('captured', 'dismissed')").Rows()
	if err != nil {
		return nil, fmt.Errorf("list processed inbox candidates: %w", err)
	}
	defer rows.Close()
	processed := inbox.ProcessedSet{}
	for rows.Next() {
		var key inbox.ProcessedKey
		if err := rows.Scan(&key.ChatID, &key.ThreadKey, &key.MessageID); err != nil {
			return nil, fmt.Errorf("scan processed inbox candidate: %w", err)
		}
		processed[key] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list processed inbox candidates: %w", err)
	}
	return processed, nil
}
