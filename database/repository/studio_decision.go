package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"telebrain/database/models"
	"telebrain/domain/studio"

	"gorm.io/gorm"
)

// decisionColumns are the columns of a task that waits, with the id of its question and the name of its studio.
const decisionColumns = taskColumns + `,
	(SELECT max(event.id) FROM studio_events event WHERE event.task_id = studio_tasks.id AND event.kind = 'asked') AS decision_id,
	(SELECT studio.name FROM studios studio WHERE studio.id = studio_tasks.studio_id) AS studio_name`

type studioDecisionRow struct {
	Task       studioTaskRow `gorm:"embedded"`
	DecisionID *int64
	StudioName string
}

// Decisions implements studio.Repository.
func (repository *StudioRepository) Decisions(ctx context.Context) ([]studio.Decision, error) {
	return decisions(repository.db.WithContext(ctx), `status = 'needs_you'`)
}

// Decision implements studio.Repository.
func (repository *StudioRepository) Decision(ctx context.Context, id int64) (studio.Decision, error) {
	db := repository.db.WithContext(ctx)
	waiting, err := decisions(db, `status = 'needs_you' AND id = (SELECT event.task_id FROM studio_events event WHERE event.id = ? AND event.kind = 'asked')`, id)
	if err != nil {
		return studio.Decision{}, err
	}
	if len(waiting) == 1 && waiting[0].ID == id {
		return waiting[0], nil
	}
	asked, err := count(db, `SELECT count(*) FROM studio_events WHERE id = ? AND kind = 'asked'`, id)
	if err != nil {
		return studio.Decision{}, err
	}
	if asked == 0 {
		return studio.Decision{}, studio.ErrNotFound
	}
	return studio.Decision{}, studio.ErrDecisionHandled
}

// decisions are the waiting questions of the tasks that match condition, the one asked first at the top.
func decisions(db *gorm.DB, condition string, arguments ...any) ([]studio.Decision, error) {
	var rows []studioDecisionRow
	if err := db.Raw(`SELECT `+decisionColumns+` FROM studio_tasks WHERE `+condition+` ORDER BY asked_at, decision_id`, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the studio decisions: %w", err)
	}
	waiting := make([]studio.Decision, 0, len(rows))
	for _, row := range rows {
		if row.DecisionID == nil || row.Task.AskedAt == nil {
			continue
		}
		waiting = append(waiting, studio.Decision{ID: *row.DecisionID, StudioName: row.StudioName, Task: row.Task.task(), AskedAt: row.Task.AskedAt.Time})
	}
	return waiting, nil
}

// waitsOn reports whether the task waits for the owner on the question with the id decisionID.
func waitsOn(tx *gorm.DB, taskID, decisionID int64) (bool, error) {
	matching, err := count(tx, `SELECT count(*) FROM studio_tasks WHERE id = ? AND status = 'needs_you'
		AND ? = (SELECT max(event.id) FROM studio_events event WHERE event.task_id = studio_tasks.id AND event.kind = 'asked')`, taskID, decisionID)
	return matching == 1, err
}

// DecisionNoticeRepository stores the one Telegram message of the waiting studio decisions in studio_decision_notice.
type DecisionNoticeRepository struct {
	db *gorm.DB
}

var _ studio.DecisionNoticeStore = (*DecisionNoticeRepository)(nil)

// NewDecisionNoticeRepository creates the repository.
func NewDecisionNoticeRepository(db *gorm.DB) *DecisionNoticeRepository {
	return &DecisionNoticeRepository{db: db}
}

type decisionNoticeRow struct {
	ChatID    int64
	MessageID int64
	ShownJSON string `gorm:"column:shown_json"`
	SentAt    models.Time
}

// Notice implements studio.DecisionNoticeStore.
func (repository *DecisionNoticeRepository) Notice(ctx context.Context) (studio.DecisionNotice, bool, error) {
	var rows []decisionNoticeRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT chat_id, message_id, shown_json, sent_at FROM studio_decision_notice`).Scan(&rows).Error; err != nil {
		return studio.DecisionNotice{}, false, fmt.Errorf("read the notice of the studio decisions: %w", err)
	}
	if len(rows) == 0 {
		return studio.DecisionNotice{}, false, nil
	}
	notice := studio.DecisionNotice{ChatID: rows[0].ChatID, MessageID: rows[0].MessageID, SentAt: rows[0].SentAt.Time}
	if err := json.Unmarshal([]byte(rows[0].ShownJSON), &notice.Shown); err != nil {
		return studio.DecisionNotice{}, false, fmt.Errorf("read what the notice of the studio decisions shows: %w", err)
	}
	return notice, true, nil
}

// SaveNotice implements studio.DecisionNoticeStore.
func (repository *DecisionNoticeRepository) SaveNotice(ctx context.Context, notice studio.DecisionNotice) error {
	err := repository.db.WithContext(ctx).Exec(`INSERT INTO studio_decision_notice (id, chat_id, message_id, shown_json, sent_at) VALUES (1, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET chat_id = excluded.chat_id, message_id = excluded.message_id, shown_json = excluded.shown_json, sent_at = excluded.sent_at`,
		notice.ChatID, notice.MessageID, mustJSON(notice.Shown), stamp(notice.SentAt)).Error
	if err != nil {
		return fmt.Errorf("store the notice of the studio decisions: %w", err)
	}
	return nil
}

// ClearNotice implements studio.DecisionNoticeStore.
func (repository *DecisionNoticeRepository) ClearNotice(ctx context.Context) error {
	if err := repository.db.WithContext(ctx).Exec(`DELETE FROM studio_decision_notice`).Error; err != nil {
		return fmt.Errorf("forget the notice of the studio decisions: %w", err)
	}
	return nil
}
