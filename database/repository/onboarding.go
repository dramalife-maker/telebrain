package repository

import (
	"context"
	"fmt"

	"telebrain/database/models"
	onboardingdomain "telebrain/domain/onboarding"

	"gorm.io/gorm"
)

const dismissedColumn = "onboarding_checklist_dismissed"

// DismissalRepository stores the dismissal of the checklist in app_settings.onboarding_checklist_dismissed.
type DismissalRepository struct {
	db *gorm.DB
}

var _ onboardingdomain.DismissalRepository = (*DismissalRepository)(nil)

// NewDismissalRepository creates the repository on db.
func NewDismissalRepository(db *gorm.DB) *DismissalRepository {
	return &DismissalRepository{db: db}
}

// settingsRow selects the single settings row. The dismissal column is read and written only through it:
// models.AppSetting must not hold the column, since SettingsRepository.Save overwrites every column of that model.
func (repository *DismissalRepository) settingsRow(ctx context.Context) *gorm.DB {
	return repository.db.WithContext(ctx).Table(models.AppSetting{}.TableName()).Where("id = ?", 1)
}

// Dismissed implements onboarding.DismissalRepository.
func (repository *DismissalRepository) Dismissed(ctx context.Context) (bool, error) {
	var stored []bool
	if err := repository.settingsRow(ctx).Pluck(dismissedColumn, &stored).Error; err != nil {
		return false, fmt.Errorf("read the checklist dismissal: %w", err)
	}
	return len(stored) > 0 && stored[0], nil
}

// Dismiss implements onboarding.DismissalRepository.
func (repository *DismissalRepository) Dismiss(ctx context.Context) error {
	update := repository.settingsRow(ctx).Where(dismissedColumn+" = ?", 0).Update(dismissedColumn, 1)
	if update.Error != nil {
		return fmt.Errorf("store the checklist dismissal: %w", update.Error)
	}
	if update.RowsAffected > 0 {
		return nil
	}
	// no row changed: there is none, or it is dismissed already
	var rows int64
	if err := repository.settingsRow(ctx).Count(&rows).Error; err != nil {
		return fmt.Errorf("find the settings row: %w", err)
	}
	if rows == 0 {
		return onboardingdomain.ErrNoSettings
	}
	return nil
}
