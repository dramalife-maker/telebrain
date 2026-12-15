package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/reminder"

	"gorm.io/gorm"
)

// ReminderNoticeRepository stores the reminder_notices and held_notices tables.
type ReminderNoticeRepository struct {
	db *gorm.DB
}

var _ reminder.Store = (*ReminderNoticeRepository)(nil)

// NewReminderNoticeRepository creates the repository on db.
func NewReminderNoticeRepository(db *gorm.DB) *ReminderNoticeRepository {
	return &ReminderNoticeRepository{db: db}
}

type reminderNoticeRow struct {
	Subject    string
	Source     string
	RemindedAt models.Time
}

// Notices implements reminder.Store.
func (repository *ReminderNoticeRepository) Notices(ctx context.Context, since time.Time) ([]reminder.Notice, error) {
	var rows []reminderNoticeRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT subject, source, reminded_at FROM reminder_notices WHERE reminded_at >= ?`,
		stamp(since)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read reminder notices: %w", err)
	}
	notices := make([]reminder.Notice, 0, len(rows))
	for _, row := range rows {
		notices = append(notices, reminder.Notice{Subject: row.Subject, Source: reminder.Source(row.Source), At: row.RemindedAt.Time})
	}
	return notices, nil
}

// Record implements reminder.Store.
func (repository *ReminderNoticeRepository) Record(ctx context.Context, source reminder.Source, subjects []string, at time.Time) error {
	if len(subjects) == 0 {
		return nil
	}
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, subject := range subjects {
			err := tx.Exec(`INSERT INTO reminder_notices (subject, source, reminded_at) VALUES (?, ?, ?)
				ON CONFLICT (subject, source) DO UPDATE SET reminded_at = excluded.reminded_at`, subject, string(source), stamp(at)).Error
			if err != nil {
				return fmt.Errorf("record reminder of %s: %w", subject, err)
			}
		}
		return nil
	})
}

// Hold implements reminder.Store.
func (repository *ReminderNoticeRepository) Hold(ctx context.Context, notice reminder.Held) error {
	if err := repository.db.WithContext(ctx).Exec(`INSERT INTO held_notices (source, subjects, text, pause, held_at) VALUES (?, ?, ?, ?, ?)`,
		string(notice.Source), reminder.JoinSubjects(notice.Subjects), notice.Text, notice.Pause, stamp(notice.HeldAt)).Error; err != nil {
		return fmt.Errorf("hold a notice: %w", err)
	}
	return nil
}

type heldNoticeRow struct {
	ID       int64
	Source   string
	Subjects string
	Text     string
	Pause    bool
	HeldAt   models.Time
}

// Held implements reminder.Store.
func (repository *ReminderNoticeRepository) Held(ctx context.Context) ([]reminder.Held, error) {
	var rows []heldNoticeRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT id, source, subjects, text, pause, held_at FROM held_notices ORDER BY held_at, id`).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read held notices: %w", err)
	}
	held := make([]reminder.Held, 0, len(rows))
	for _, row := range rows {
		held = append(held, reminder.Held{ID: row.ID, Source: reminder.Source(row.Source), Subjects: reminder.SplitSubjects(row.Subjects),
			Text: row.Text, Pause: row.Pause, HeldAt: row.HeldAt.Time})
	}
	return held, nil
}

// Release implements reminder.Store.
func (repository *ReminderNoticeRepository) Release(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if err := repository.db.WithContext(ctx).Exec(`DELETE FROM held_notices WHERE id IN ?`, ids).Error; err != nil {
		return fmt.Errorf("release held notices: %w", err)
	}
	return nil
}

// Prune implements reminder.Store.
func (repository *ReminderNoticeRepository) Prune(ctx context.Context, before time.Time) error {
	if err := repository.db.WithContext(ctx).Exec(`DELETE FROM reminder_notices WHERE reminded_at < ?`, stamp(before)).Error; err != nil {
		return fmt.Errorf("prune reminder notices: %w", err)
	}
	return nil
}
