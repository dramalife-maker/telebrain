package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/audit"

	"gorm.io/gorm"
)

// AuditRepository stores the audit_log table.
type AuditRepository struct {
	db *gorm.DB
}

var _ audit.Repository = (*AuditRepository)(nil)

// NewAuditRepository creates the repository.
func NewAuditRepository(db *gorm.DB) *AuditRepository { return &AuditRepository{db: db} }

// Add implements audit.Repository.
func (repository *AuditRepository) Add(ctx context.Context, content string, at time.Time) error {
	row := models.AuditLog{Content: content, CreatedAt: models.Time{Time: at}}
	if err := repository.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	return nil
}

// Trim implements audit.Repository.
func (repository *AuditRepository) Trim(ctx context.Context, keep int) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(
		"DELETE FROM audit_log WHERE id <= (SELECT id FROM audit_log ORDER BY id DESC LIMIT 1 OFFSET ?)", keep)
	if result.Error != nil {
		return 0, fmt.Errorf("trim audit log: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// Recent implements audit.Repository.
func (repository *AuditRepository) Recent(ctx context.Context, limit int) ([]string, error) {
	var contents []string
	err := repository.db.WithContext(ctx).Model(&models.AuditLog{}).Order("id DESC").Limit(limit).Pluck("content", &contents).Error
	if err != nil {
		return nil, fmt.Errorf("read audit log: %w", err)
	}
	for left, right := 0, len(contents)-1; left < right; left, right = left+1, right-1 {
		contents[left], contents[right] = contents[right], contents[left]
	}
	return contents, nil
}
