package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/hometopic"

	"gorm.io/gorm"
)

// HomeTopicRepository stores the topics telebrain makes in the home chat in home_topics.
type HomeTopicRepository struct {
	db *gorm.DB
}

var _ hometopic.Repository = (*HomeTopicRepository)(nil)

// NewHomeTopicRepository creates the repository.
func NewHomeTopicRepository(db *gorm.DB) *HomeTopicRepository {
	return &HomeTopicRepository{db: db}
}

type homeTopicRow struct {
	Kind      string
	ThreadID  *int64
	Status    string
	CreatedAt models.Time
}

// List implements hometopic.Repository.
func (repository *HomeTopicRepository) List(ctx context.Context, chatID int64) ([]hometopic.Topic, error) {
	var rows []homeTopicRow
	err := repository.db.WithContext(ctx).Raw(`SELECT kind, thread_id, status, created_at FROM home_topics WHERE chat_id = ? ORDER BY id`, chatID).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read the home topics: %w", err)
	}
	topics := make([]hometopic.Topic, 0, len(rows))
	for _, row := range rows {
		topic := hometopic.Topic{Kind: hometopic.Kind(row.Kind), Status: hometopic.Status(row.Status), CreatedAt: row.CreatedAt.Time}
		if row.ThreadID != nil {
			topic.ThreadID = *row.ThreadID
		}
		topics = append(topics, topic)
	}
	return topics, nil
}

// Activate implements hometopic.Repository.
func (repository *HomeTopicRepository) Activate(ctx context.Context, chatID int64, kind hometopic.Kind, threadID int64, at time.Time) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		former := tx.Exec(`UPDATE home_topics SET status = 'retired' WHERE chat_id = ? AND kind = ? AND status = 'active' AND thread_id <> ?`,
			chatID, string(kind), threadID)
		if former.Error != nil {
			return former.Error
		}
		return putHomeTopic(tx, chatID, kind, threadID, hometopic.Active, at)
	})
	if err != nil {
		return fmt.Errorf("store the home topic %s: %w", kind, err)
	}
	return nil
}

// Retire implements hometopic.Repository.
func (repository *HomeTopicRepository) Retire(ctx context.Context, chatID int64, kind hometopic.Kind, threadID int64, at time.Time) error {
	if err := putHomeTopic(repository.db.WithContext(ctx), chatID, kind, threadID, hometopic.Retired, at); err != nil {
		return fmt.Errorf("retire the home topic %s: %w", kind, err)
	}
	return nil
}

// Refuse implements hometopic.Repository.
func (repository *HomeTopicRepository) Refuse(ctx context.Context, chatID int64, kind hometopic.Kind, threadID int64, at time.Time) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if threadID != 0 {
			if err := putHomeTopic(tx, chatID, kind, threadID, hometopic.Retired, at); err != nil {
				return err
			}
		}
		return tx.Exec(`INSERT INTO home_topics (chat_id, kind, thread_id, status, created_at) VALUES (?, ?, NULL, 'refused', ?)
			ON CONFLICT (chat_id, kind, status) WHERE status <> 'retired' DO UPDATE SET created_at = excluded.created_at`,
			chatID, string(kind), stamp(at)).Error
	})
	if err != nil {
		return fmt.Errorf("store the refused home topic %s: %w", kind, err)
	}
	return nil
}

// putHomeTopic stores a topic with status, or gives the stored one that status; a topic stored with another kind is an
// error.
func putHomeTopic(db *gorm.DB, chatID int64, kind hometopic.Kind, threadID int64, status hometopic.Status, at time.Time) error {
	result := db.Exec(`INSERT INTO home_topics (chat_id, kind, thread_id, status, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (chat_id, thread_id) DO UPDATE SET status = excluded.status WHERE kind = excluded.kind`,
		chatID, string(kind), threadID, string(status), stamp(at))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("topic %d is stored with another kind", threadID)
	}
	return nil
}
