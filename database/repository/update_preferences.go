package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"telebrain/database/models"
	settingsdomain "telebrain/domain/settings"

	"gorm.io/gorm"
)

// UpdatePreferencesRepository stores the preferences about new versions as state keys of app_settings; a key without a
// row has its default.
type UpdatePreferencesRepository struct {
	db *gorm.DB
}

var _ settingsdomain.UpdatePreferences = (*UpdatePreferencesRepository)(nil)

// NewUpdatePreferencesRepository creates the repository on db.
func NewUpdatePreferencesRepository(db *gorm.DB) *UpdatePreferencesRepository {
	return &UpdatePreferencesRepository{db: db}
}

// AutoCheck implements settings.UpdatePreferences.
func (repository *UpdatePreferencesRepository) AutoCheck(ctx context.Context) (bool, error) {
	var isOn bool
	err := repository.read(ctx, settingsdomain.KeyUpdateAutoCheck, &isOn)
	return isOn, err
}

// SetAutoCheck implements settings.UpdatePreferences.
func (repository *UpdatePreferencesRepository) SetAutoCheck(ctx context.Context, isOn bool) error {
	return repository.write(ctx, settingsdomain.KeyUpdateAutoCheck, isOn)
}

// SkippedVersion implements settings.UpdatePreferences.
func (repository *UpdatePreferencesRepository) SkippedVersion(ctx context.Context) (string, error) {
	var version string
	err := repository.read(ctx, settingsdomain.KeyUpdateSkippedVersion, &version)
	return version, err
}

// SetSkippedVersion implements settings.UpdatePreferences.
func (repository *UpdatePreferencesRepository) SetSkippedVersion(ctx context.Context, version string) error {
	return repository.write(ctx, settingsdomain.KeyUpdateSkippedVersion, version)
}

func (repository *UpdatePreferencesRepository) read(ctx context.Context, key string, target any) error {
	return readStateValue(ctx, repository.db, key, target)
}

func (repository *UpdatePreferencesRepository) write(ctx context.Context, key string, value any) error {
	return writeStateValue(ctx, repository.db, key, value)
}

// readStateValue reads the JSON value of a state key into target; a key without a row has its default.
func readStateValue(ctx context.Context, db *gorm.DB, key string, target any) error {
	var values []string
	if err := db.WithContext(ctx).Model(&models.Setting{}).Where("key = ?", key).Pluck("value", &values).Error; err != nil {
		return fmt.Errorf("read %s: %w", key, err)
	}
	var text string
	if len(values) > 0 {
		text = values[0]
	} else {
		setting, _ := settingsdomain.LookupSetting(key)
		text = setting.Default
	}
	if err := json.Unmarshal([]byte(text), target); err != nil {
		return &settingsdomain.SettingError{Key: key, Reason: "儲存值的型別不符"}
	}
	return nil
}

func writeStateValue(ctx context.Context, db *gorm.DB, key string, value any) error {
	text, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s: %w", key, err)
	}
	if err := db.WithContext(ctx).Exec(upsertSetting, key, string(text)).Error; err != nil {
		return fmt.Errorf("write %s: %w", key, err)
	}
	return nil
}
