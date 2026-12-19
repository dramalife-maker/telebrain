package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/homemessage"

	"gorm.io/gorm"
)

// HomeMessageRepository stores the owner's messages of the main conversation in home_messages.
type HomeMessageRepository struct {
	db *gorm.DB
}

// NewHomeMessageRepository creates the repository.
func NewHomeMessageRepository(db *gorm.DB) *HomeMessageRepository {
	return &HomeMessageRepository{db: db}
}

type homeMessageRow struct {
	ID                int64
	ChatID            string
	ThreadID          *string
	PlatformMessageID string
	Body              string
	AttachmentsJSON   string `gorm:"column:attachments_json"`
	SentAt            models.Time
	CreatedAt         models.Time
}

func (row homeMessageRow) message() homemessage.Message {
	message := homemessage.Message{
		ID: row.ID, ChatID: row.ChatID, ThreadID: row.ThreadID, PlatformMessageID: row.PlatformMessageID, Body: row.Body,
		Attachments: []homemessage.Attachment{}, SentAt: row.SentAt.Time, CreatedAt: row.CreatedAt.Time,
	}
	_ = json.Unmarshal([]byte(row.AttachmentsJSON), &message.Attachments)
	return message
}

const homeMessageColumns = `id, chat_id, thread_id, platform_message_id, body, attachments_json, sent_at, created_at`

// Record implements homemessage.Repository.
func (repository *HomeMessageRepository) Record(ctx context.Context, message homemessage.Message) (homemessage.Message, error) {
	cleaned, ok := message.Clean()
	if !ok {
		return homemessage.Message{}, fmt.Errorf("record a main-conversation message: no text, attachment, chat or message id")
	}
	var rows []homeMessageRow
	err := repository.db.WithContext(ctx).Raw(`INSERT INTO home_messages (chat_id, thread_id, platform_message_id, body, attachments_json, sent_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (chat_id, platform_message_id) DO UPDATE SET id = id RETURNING `+homeMessageColumns,
		cleaned.ChatID, cleaned.ThreadID, cleaned.PlatformMessageID, cleaned.Body, mustJSON(cleaned.Attachments), stamp(cleaned.SentAt), stamp(cleaned.CreatedAt)).Scan(&rows).Error
	if err != nil {
		return homemessage.Message{}, fmt.Errorf("record a main-conversation message: %w", err)
	}
	if len(rows) == 0 {
		return homemessage.Message{}, homemessage.ErrNotFound
	}
	return rows[0].message(), nil
}

// Messages implements homemessage.Repository.
func (repository *HomeMessageRepository) Messages(ctx context.Context, ids []int64) ([]homemessage.Message, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []homeMessageRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT `+homeMessageColumns+` FROM home_messages WHERE id IN ?`, ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read main-conversation messages: %w", err)
	}
	byID := make(map[int64]homemessage.Message, len(rows))
	for _, row := range rows {
		byID[row.ID] = row.message()
	}
	messages := make([]homemessage.Message, 0, len(rows))
	for _, id := range ids {
		if message, found := byID[id]; found {
			messages = append(messages, message)
		}
	}
	return messages, nil
}

// Prune implements homemessage.Repository.
func (repository *HomeMessageRepository) Prune(ctx context.Context, before time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`DELETE FROM home_messages WHERE sent_at < ?`, stamp(before))
	if result.Error != nil {
		return 0, fmt.Errorf("prune main-conversation messages: %w", result.Error)
	}
	return result.RowsAffected, nil
}
