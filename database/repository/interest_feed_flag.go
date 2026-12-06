package repository

import (
	"context"

	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"

	"gorm.io/gorm"
)

// InterestFeedFlagRepository stores that the default interest feed schedule was created, as the state flag
// state.schedule_interest_feed_seeded of app_settings. A settings save neither writes nor clears it.
type InterestFeedFlagRepository struct {
	db *gorm.DB
}

var _ schedule.SeedFlag = (*InterestFeedFlagRepository)(nil)

// NewInterestFeedFlagRepository creates the repository on db.
func NewInterestFeedFlagRepository(db *gorm.DB) *InterestFeedFlagRepository {
	return &InterestFeedFlagRepository{db: db}
}

// Seeded implements schedule.SeedFlag.
func (repository *InterestFeedFlagRepository) Seeded(ctx context.Context) (bool, error) {
	return readStateFlag(repository.db.WithContext(ctx), settingsdomain.KeyInterestFeedSeeded)
}

// MarkSeeded implements schedule.SeedFlag.
func (repository *InterestFeedFlagRepository) MarkSeeded(ctx context.Context) error {
	return writeStateFlag(repository.db.WithContext(ctx), settingsdomain.KeyInterestFeedSeeded, true)
}
