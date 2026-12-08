package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// InboxAdviceOutboundRepository stores the inbox_advice_outbound table.
type InboxAdviceOutboundRepository struct {
	db *gorm.DB
}

var (
	_ inbox.OutboundRepository = (*InboxAdviceOutboundRepository)(nil)
	_ inbox.AutoSendCounts     = (*InboxAdviceOutboundRepository)(nil)
)

// NewInboxAdviceOutboundRepository creates the repository on db.
func NewInboxAdviceOutboundRepository(db *gorm.DB) *InboxAdviceOutboundRepository {
	return &InboxAdviceOutboundRepository{db: db}
}

type outboundRow struct {
	ID                int64
	AdviceID          *int64
	Origin            string
	OriginKind        string
	Text              string
	ChatID            int64
	ThreadKey         string
	ReplyToMessageID  *int64
	TelegramMessageID *int64
	Status            string
	Error             *string
	IdempotencyKey    *string
	CreatedAt         models.Time
}

const outboundColumns = `id, advice_id, origin, origin_kind, text, chat_id, thread_key, reply_to_message_id, telegram_message_id, status, error, idempotency_key, created_at`

func (row outboundRow) record() inbox.OutboundRecord {
	return inbox.OutboundRecord{
		ID: row.ID, AdviceID: row.AdviceID, Origin: row.Origin, Kind: row.OriginKind, Text: row.Text, ChatID: row.ChatID, ThreadKey: row.ThreadKey,
		ReplyToMessageID: row.ReplyToMessageID, TelegramMessageID: row.TelegramMessageID, Status: row.Status, Error: row.Error,
		IdempotencyKey: row.IdempotencyKey, CreatedAt: row.CreatedAt.Time,
	}
}

// Begin implements inbox.OutboundRepository.
func (repository *InboxAdviceOutboundRepository) Begin(ctx context.Context, send inbox.NewOutbound, now time.Time) (int64, *inbox.OutboundRecord, error) {
	var key *string
	if send.IdempotencyKey != "" {
		key = &send.IdempotencyKey
	}
	var (
		id       int64
		existing *inbox.OutboundRecord
	)
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`INSERT INTO inbox_advice_outbound
			(advice_id, origin, origin_kind, text, chat_id, thread_key, reply_to_message_id, status, idempotency_key, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?) ON CONFLICT DO NOTHING`,
			send.AdviceID, send.Origin, send.Kind, send.Text, send.ChatID, send.ThreadKey, send.ReplyToMessageID, key, stamp(now))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			return tx.Raw(`SELECT last_insert_rowid()`).Scan(&id).Error
		}
		if key == nil {
			return nil
		}
		var err error
		existing, err = findByKey(tx, *key)
		return err
	})
	if err != nil {
		return 0, nil, fmt.Errorf("record outbound send: %w", err)
	}
	return id, existing, nil
}

func findByKey(db *gorm.DB, key string) (*inbox.OutboundRecord, error) {
	var rows []outboundRow
	if err := db.Raw(`SELECT `+outboundColumns+` FROM inbox_advice_outbound WHERE idempotency_key = ?`, key).Scan(&rows).Error; err != nil || len(rows) != 1 {
		return nil, err
	}
	record := rows[0].record()
	return &record, nil
}

// FindByKey implements inbox.OutboundRepository.
func (repository *InboxAdviceOutboundRepository) FindByKey(ctx context.Context, key string) (*inbox.OutboundRecord, error) {
	record, err := findByKey(repository.db.WithContext(ctx), key)
	if err != nil {
		return nil, fmt.Errorf("find outbound send: %w", err)
	}
	return record, nil
}

// MarkSent implements inbox.OutboundRepository. Completing a manual send also records the decision of the owner, at the
// time the send began, in the same transaction.
func (repository *InboxAdviceOutboundRepository) MarkSent(ctx context.Context, id, telegramMessageID int64) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE inbox_advice_outbound SET status = 'sent', telegram_message_id = ?, error = NULL WHERE id = ? AND status = 'pending'`,
			telegramMessageID, id)
		if result.Error != nil || result.RowsAffected != 1 {
			return result.Error
		}
		return tx.Exec(`INSERT INTO inbox_owner_decisions (advice_id, source_chat_id, source_chat_title, action, detail, created_at)
			SELECT b.id, b.source_chat_id, b.source_chat_title, ?,
				json_object('draft', substr(CASE WHEN json_valid(b.result_json) THEN json_extract(b.result_json, '$.reply_draft') END, 1, ?),
					'sent', substr(o.text, 1, ?)),
				o.created_at
			FROM inbox_advice_outbound o JOIN inbox_advice_batches b ON b.id = o.advice_id WHERE o.id = ? AND o.origin = ?`,
			inbox.DecisionSend, inbox.MaxDecisionSendChars, inbox.MaxDecisionSendChars, id, inbox.OutboundManual).Error
	})
	if err != nil {
		return fmt.Errorf("finish outbound send %d: %w", id, err)
	}
	return nil
}

// MarkFailed implements inbox.OutboundRepository.
func (repository *InboxAdviceOutboundRepository) MarkFailed(ctx context.Context, id int64, code string) error {
	return repository.finish(ctx, id, `UPDATE inbox_advice_outbound SET status = 'failed', error = ? WHERE id = ? AND status = 'pending'`, code, id)
}

func (repository *InboxAdviceOutboundRepository) finish(ctx context.Context, id int64, statement string, arguments ...any) error {
	if err := repository.db.WithContext(ctx).Exec(statement, arguments...).Error; err != nil {
		return fmt.Errorf("finish outbound send %d: %w", id, err)
	}
	return nil
}

// ListForAdvice implements inbox.OutboundRepository.
func (repository *InboxAdviceOutboundRepository) ListForAdvice(ctx context.Context, adviceID int64) ([]inbox.OutboundRecord, error) {
	var rows []outboundRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT `+outboundColumns+` FROM inbox_advice_outbound WHERE advice_id = ? ORDER BY id`, adviceID).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list outbound sends: %w", err)
	}
	records := make([]inbox.OutboundRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, row.record())
	}
	return records, nil
}

// FailStalePending implements inbox.OutboundRepository.
func (repository *InboxAdviceOutboundRepository) FailStalePending(ctx context.Context, cutoff time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`UPDATE inbox_advice_outbound SET status = 'failed', error = ? WHERE status = 'pending' AND created_at < ?`, inbox.OutboundCodeStale, stamp(cutoff))
	if result.Error != nil {
		return 0, fmt.Errorf("fail stale outbound sends: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// AutoSentBetween implements inbox.AutoSendCounts.
func (repository *InboxAdviceOutboundRepository) AutoSentBetween(ctx context.Context, from, to time.Time) (int, error) {
	return repository.count(ctx, `origin = 'auto' AND status = 'sent' AND created_at >= ? AND created_at < ?`, stamp(from), stamp(to))
}

// AutoSentInChatSince implements inbox.AutoSendCounts.
func (repository *InboxAdviceOutboundRepository) AutoSentInChatSince(ctx context.Context, chatID int64, since time.Time) (int, error) {
	return repository.count(ctx, `origin = 'auto' AND status = 'sent' AND chat_id = ? AND created_at > ?`, chatID, stamp(since))
}

func (repository *InboxAdviceOutboundRepository) count(ctx context.Context, condition string, arguments ...any) (int, error) {
	var count int
	if err := repository.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM inbox_advice_outbound WHERE `+condition, arguments...).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("count automatic sends: %w", err)
	}
	return count, nil
}

// LastAutoSentAt implements inbox.AutoSendCounts.
func (repository *InboxAdviceOutboundRepository) LastAutoSentAt(ctx context.Context) (time.Time, bool, error) {
	var last *models.Time
	if err := repository.db.WithContext(ctx).Raw(`SELECT MAX(created_at) FROM inbox_advice_outbound WHERE origin = 'auto' AND status = 'sent'`).Scan(&last).Error; err != nil {
		return time.Time{}, false, fmt.Errorf("read the last automatic send: %w", err)
	}
	if last == nil || last.IsZero() {
		return time.Time{}, false, nil
	}
	return last.Time, true, nil
}

// ListAutoSent implements inbox.AutoSendCounts.
func (repository *InboxAdviceOutboundRepository) ListAutoSent(ctx context.Context, from, to time.Time) ([]inbox.OutboundRecord, error) {
	var rows []outboundRow
	err := repository.db.WithContext(ctx).Raw(`SELECT `+outboundColumns+` FROM inbox_advice_outbound
		WHERE origin = 'auto' AND status = 'sent' AND created_at >= ? AND created_at < ? ORDER BY id`, stamp(from), stamp(to)).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list automatic sends: %w", err)
	}
	records := make([]inbox.OutboundRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, row.record())
	}
	return records, nil
}

// Reject implements inbox.OutboundRepository.
func (repository *InboxAdviceOutboundRepository) Reject(ctx context.Context, send inbox.NewOutbound, code string, now time.Time) error {
	err := repository.db.WithContext(ctx).Exec(`INSERT INTO inbox_advice_outbound
		(advice_id, origin, origin_kind, text, chat_id, thread_key, reply_to_message_id, status, error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'rejected', ?, ?)`,
		send.AdviceID, send.Origin, send.Kind, send.Text, send.ChatID, send.ThreadKey, send.ReplyToMessageID, code, stamp(now)).Error
	if err != nil {
		return fmt.Errorf("record a rejected send: %w", err)
	}
	return nil
}

// MatchAuto implements inbox.OutboundRepository.
func (repository *InboxAdviceOutboundRepository) MatchAuto(ctx context.Context, chatID, messageID int64, text string) (bool, error) {
	count, err := repository.count(ctx, `origin = 'auto' AND chat_id = ? AND (telegram_message_id = ? OR (status = 'pending' AND text = ?))`, chatID, messageID, text)
	return count > 0, err
}

// AutoSentByAdvice implements inbox.AutoSendCounts.
func (repository *InboxAdviceOutboundRepository) AutoSentByAdvice(ctx context.Context, adviceIDs []int64) (map[int64]int, error) {
	counts := map[int64]int{}
	if len(adviceIDs) == 0 {
		return counts, nil
	}
	var rows []struct {
		AdviceID int64
		Sent     int
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT advice_id, COUNT(*) AS sent FROM inbox_advice_outbound
		WHERE origin = 'auto' AND status = 'sent' AND advice_id IN ? GROUP BY advice_id`, adviceIDs).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("count the automatic sends of advice: %w", err)
	}
	for _, row := range rows {
		counts[row.AdviceID] = row.Sent
	}
	return counts, nil
}
