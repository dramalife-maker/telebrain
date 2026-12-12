package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/heartbeat"

	"pkg/taipei"

	"gorm.io/gorm"
)

// HeartbeatNoticeRepository stores the heartbeat_notices and heartbeat_deliveries tables.
type HeartbeatNoticeRepository struct {
	db *gorm.DB
}

var _ heartbeat.NoticeStore = (*HeartbeatNoticeRepository)(nil)

// NewHeartbeatNoticeRepository creates the repository on db.
func NewHeartbeatNoticeRepository(db *gorm.DB) *HeartbeatNoticeRepository {
	return &HeartbeatNoticeRepository{db: db}
}

type heartbeatNoticeRow struct {
	Subject        string
	Kind           string
	LastNotifiedAt models.Time
}

// Notices implements heartbeat.NoticeStore.
func (repository *HeartbeatNoticeRepository) Notices(ctx context.Context) ([]heartbeat.Notice, error) {
	var rows []heartbeatNoticeRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT subject, kind, last_notified_at FROM heartbeat_notices`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read heartbeat notices: %w", err)
	}
	notices := make([]heartbeat.Notice, 0, len(rows))
	for _, row := range rows {
		notices = append(notices, heartbeat.Notice{Subject: row.Subject, Kind: heartbeat.Kind(row.Kind), NotifiedAt: row.LastNotifiedAt.Time})
	}
	return notices, nil
}

// CountDelivered implements heartbeat.NoticeStore.
func (repository *HeartbeatNoticeRepository) CountDelivered(ctx context.Context, day time.Time) (int, error) {
	start := startOfDay(day)
	var count int
	err := repository.db.WithContext(ctx).Raw(`SELECT count(*) FROM heartbeat_deliveries WHERE delivered_at >= ? AND delivered_at < ?`,
		stamp(start), stamp(start.AddDate(0, 0, 1))).Scan(&count).Error
	if err != nil {
		return 0, fmt.Errorf("count heartbeat deliveries: %w", err)
	}
	return count, nil
}

func startOfDay(moment time.Time) time.Time {
	local := taipei.In(moment)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, taipei.Location)
}

// RecordDelivery implements heartbeat.NoticeStore.
func (repository *HeartbeatNoticeRepository) RecordDelivery(ctx context.Context, findings []heartbeat.Finding, at time.Time) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO heartbeat_deliveries (delivered_at) VALUES (?)`, stamp(at)).Error; err != nil {
			return fmt.Errorf("record heartbeat delivery: %w", err)
		}
		return recordNotices(tx, findings, at)
	})
}

// RecordNotices implements heartbeat.NoticeStore.
func (repository *HeartbeatNoticeRepository) RecordNotices(ctx context.Context, findings []heartbeat.Finding, at time.Time) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return recordNotices(tx, findings, at) })
}

func recordNotices(tx *gorm.DB, findings []heartbeat.Finding, at time.Time) error {
	for _, finding := range findings {
		err := tx.Exec(`INSERT INTO heartbeat_notices (subject, kind, last_notified_at) VALUES (?, ?, ?)
			ON CONFLICT (subject, kind) DO UPDATE SET last_notified_at = excluded.last_notified_at`, finding.Subject, string(finding.Kind), stamp(at)).Error
		if err != nil {
			return fmt.Errorf("record heartbeat notice %s: %w", finding.Subject, err)
		}
	}
	return nil
}

// Prune implements heartbeat.NoticeStore.
func (repository *HeartbeatNoticeRepository) Prune(ctx context.Context, before time.Time) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		cutoff := stamp(before)
		if err := tx.Exec(`DELETE FROM heartbeat_notices WHERE last_notified_at < ?`, cutoff).Error; err != nil {
			return fmt.Errorf("prune heartbeat notices: %w", err)
		}
		if err := tx.Exec(`DELETE FROM heartbeat_deliveries WHERE delivered_at < ?`, cutoff).Error; err != nil {
			return fmt.Errorf("prune heartbeat deliveries: %w", err)
		}
		return nil
	})
}
