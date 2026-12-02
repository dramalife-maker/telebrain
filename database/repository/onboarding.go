package repository

import (
	"context"
	"fmt"

	onboardingdomain "telebrain/domain/onboarding"
	settingsdomain "telebrain/domain/settings"

	"gorm.io/gorm"
)

// DismissalRepository stores the dismissal of the checklist as the state flag state.onboarding_checklist_dismissed of
// app_settings.
type DismissalRepository struct {
	db *gorm.DB
}

var _ onboardingdomain.DismissalRepository = (*DismissalRepository)(nil)

// NewDismissalRepository creates the repository on db.
func NewDismissalRepository(db *gorm.DB) *DismissalRepository {
	return &DismissalRepository{db: db}
}

// Dismissed implements onboarding.DismissalRepository.
func (repository *DismissalRepository) Dismissed(ctx context.Context) (bool, error) {
	return readStateFlag(repository.db.WithContext(ctx), settingsdomain.KeyOnboardingDismissed)
}

// countSavedSettings counts the rows that are not a state flag.
const countSavedSettings = `SELECT COUNT(*) FROM app_settings WHERE substr(key, 1, 6) != 'state.'`

// Dismiss implements onboarding.DismissalRepository: it is onboarding.ErrNoSettings while no settings are saved, and a
// flag that is set already writes nothing.
func (repository *DismissalRepository) Dismiss(ctx context.Context) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var saved int64
		if err := tx.Raw(countSavedSettings).Scan(&saved).Error; err != nil {
			return fmt.Errorf("find the settings: %w", err)
		}
		if saved == 0 {
			return onboardingdomain.ErrNoSettings
		}
		return writeStateFlag(tx, settingsdomain.KeyOnboardingDismissed, true)
	})
}
