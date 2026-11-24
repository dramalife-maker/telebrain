package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/attachment"

	"gorm.io/gorm"
)

// DownloadRepository stores the doc_downloads table.
type DownloadRepository struct {
	db *gorm.DB
}

var _ attachment.Repository = (*DownloadRepository)(nil)

// NewDownloadRepository creates the repository.
func NewDownloadRepository(db *gorm.DB) *DownloadRepository { return &DownloadRepository{db: db} }

// Add implements attachment.Repository.
func (repository *DownloadRepository) Add(ctx context.Context, download attachment.Download) error {
	row := models.DocDownload{
		ChatID: download.ChatID, ThreadID: download.ThreadID, MessageID: download.MessageID, FileName: download.FileName,
		AbsolutePath: download.AbsolutePath, TgFileID: download.TelegramFileID, DownloadedAt: models.Time{Time: download.DownloadedAt},
	}
	if err := repository.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("record download: %w", err)
	}
	return nil
}

// Expired implements attachment.Repository.
func (repository *DownloadRepository) Expired(ctx context.Context, cutoff time.Time) ([]attachment.Download, error) {
	var rows []models.DocDownload
	err := repository.db.WithContext(ctx).
		Where("deleted = ? AND downloaded_at < ?", false, models.Time{Time: cutoff}).
		Order("id").Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list expired downloads: %w", err)
	}
	downloads := make([]attachment.Download, 0, len(rows))
	for _, row := range rows {
		download := attachment.Download{
			ID: row.ID, ChatID: row.ChatID, ThreadID: row.ThreadID, MessageID: row.MessageID, FileName: row.FileName,
			AbsolutePath: row.AbsolutePath, TelegramFileID: row.TgFileID, DownloadedAt: row.DownloadedAt.Time, Deleted: row.Deleted,
		}
		if row.DeletedAt != nil {
			download.DeletedAt = &row.DeletedAt.Time
		}
		downloads = append(downloads, download)
	}
	return downloads, nil
}

// MarkDeleted implements attachment.Repository.
func (repository *DownloadRepository) MarkDeleted(ctx context.Context, id int64, at time.Time) error {
	err := repository.db.WithContext(ctx).Model(&models.DocDownload{}).Where("id = ?", id).
		Updates(map[string]any{"deleted": true, "deleted_at": models.Time{Time: at}}).Error
	if err != nil {
		return fmt.Errorf("mark download deleted: %w", err)
	}
	return nil
}
