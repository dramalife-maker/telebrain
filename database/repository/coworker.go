package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/domain/coworker"

	"gorm.io/gorm"
)

// CoworkerQuestionRepository stores the coworker_questions table.
type CoworkerQuestionRepository struct {
	db *gorm.DB
}

var _ coworker.Repository = (*CoworkerQuestionRepository)(nil)

// NewCoworkerQuestionRepository creates the repository on db.
func NewCoworkerQuestionRepository(db *gorm.DB) *CoworkerQuestionRepository {
	return &CoworkerQuestionRepository{db: db}
}

const coworkerQuestionColumns = `SELECT id, chat_id, thread_id, asker_name, asker_message_id, question AS text, status,
	notice_chat_id, notice_message_id, answer FROM coworker_questions `

// Create implements coworker.Repository; the count and the insert are one statement.
func (repository *CoworkerQuestionRepository) Create(ctx context.Context, question coworker.Question, now time.Time) (int64, error) {
	var ids []int64
	err := repository.db.WithContext(ctx).Raw(`INSERT INTO coworker_questions (chat_id, thread_id, asker_name, asker_message_id, question, created_at)
		SELECT ?, ?, ?, ?, ?, ? WHERE (SELECT COUNT(*) FROM coworker_questions WHERE chat_id = ? AND status = 'pending') < ? RETURNING id`,
		question.ChatID, question.ThreadID, question.AskerName, question.AskerMessageID, question.Text, stamp(now),
		question.ChatID, coworker.MaxPendingPerChat).Scan(&ids).Error
	if err != nil {
		return 0, fmt.Errorf("store a coworker question: %w", err)
	}
	if len(ids) == 0 {
		return 0, coworker.ErrTooMany
	}
	return ids[0], nil
}

// HasPending implements coworker.Repository.
func (repository *CoworkerQuestionRepository) HasPending(ctx context.Context, chatID int64, text string) (bool, error) {
	var count int64
	if err := repository.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM coworker_questions WHERE chat_id = ? AND status = 'pending' AND question = ?`,
		chatID, text).Scan(&count).Error; err != nil {
		return false, fmt.Errorf("look for a coworker question: %w", err)
	}
	return count > 0, nil
}

// SetNotice implements coworker.Repository.
func (repository *CoworkerQuestionRepository) SetNotice(ctx context.Context, id, chatID, messageID int64) error {
	if err := repository.db.WithContext(ctx).Exec(`UPDATE coworker_questions SET notice_chat_id = ?, notice_message_id = ? WHERE id = ?`,
		chatID, messageID, id).Error; err != nil {
		return fmt.Errorf("record the notice of question %d: %w", id, err)
	}
	return nil
}

// Get implements coworker.Repository.
func (repository *CoworkerQuestionRepository) Get(ctx context.Context, id int64) (coworker.Question, error) {
	return repository.one(ctx, coworkerQuestionColumns+`WHERE id = ?`, id)
}

// ByNotice implements coworker.Repository.
func (repository *CoworkerQuestionRepository) ByNotice(ctx context.Context, chatID, messageID int64) (coworker.Question, error) {
	return repository.one(ctx, coworkerQuestionColumns+`WHERE notice_chat_id = ? AND notice_message_id = ?`, chatID, messageID)
}

func (repository *CoworkerQuestionRepository) one(ctx context.Context, query string, arguments ...any) (coworker.Question, error) {
	var rows []coworker.Question
	if err := repository.db.WithContext(ctx).Raw(query, arguments...).Scan(&rows).Error; err != nil {
		return coworker.Question{}, fmt.Errorf("read a coworker question: %w", err)
	}
	if len(rows) == 0 {
		return coworker.Question{}, coworker.ErrNotFound
	}
	return rows[0], nil
}

// Answer implements coworker.Repository.
func (repository *CoworkerQuestionRepository) Answer(ctx context.Context, id int64, answer string, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE coworker_questions SET status = 'answered', answer = ?, answered_at = ? WHERE id = ? AND status = 'pending'`,
		answer, stamp(now), id)
}

// Reopen implements coworker.Repository.
func (repository *CoworkerQuestionRepository) Reopen(ctx context.Context, id int64) error {
	_, err := repository.changed(ctx, `UPDATE coworker_questions SET status = 'pending', answer = NULL, answered_at = NULL WHERE id = ? AND status = 'answered'`, id)
	return err
}

// Dismiss implements coworker.Repository.
func (repository *CoworkerQuestionRepository) Dismiss(ctx context.Context, id int64, now time.Time) (bool, error) {
	return repository.changed(ctx, `UPDATE coworker_questions SET status = 'dismissed', answered_at = ? WHERE id = ? AND status = 'pending'`, stamp(now), id)
}

// Prune implements coworker.Repository.
func (repository *CoworkerQuestionRepository) Prune(ctx context.Context, cutoff time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`DELETE FROM coworker_questions WHERE created_at < ?`, stamp(cutoff))
	if result.Error != nil {
		return 0, fmt.Errorf("prune coworker questions: %w", result.Error)
	}
	return result.RowsAffected, nil
}

func (repository *CoworkerQuestionRepository) changed(ctx context.Context, statement string, arguments ...any) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(statement, arguments...)
	if result.Error != nil {
		return false, fmt.Errorf("update a coworker question: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}
