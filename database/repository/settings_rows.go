package repository

import (
	"context"
	"fmt"
	"strings"

	"telebrain/database/models"
	settingsdomain "telebrain/domain/settings"

	"gorm.io/gorm"
)

// settingStamp is the time a row is written, in Taiwan time with its offset.
const settingStamp = `(strftime('%Y-%m-%d %H:%M:%S', 'now', '+8 hours') || '+08:00')`

// upsertSetting writes a row and counts as a write only when the value changes. The statement is a constant; key and
// value are bound.
const upsertSetting = `INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, ` + settingStamp + `)
	ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at WHERE app_settings.value != excluded.value`

const deleteSetting = `DELETE FROM app_settings WHERE key = ?`

// writeSettingRows brings the settings keys of app_settings to rows: a row is written when its value differs from the
// stored one and deleted when its key has no value any more. State flags and rows no setting declares are left alone.
func writeSettingRows(tx *gorm.DB, rows []settingsdomain.SettingRow) error {
	stored, err := readSettingRows(tx)
	if err != nil {
		return err
	}
	wanted := make(map[string]string, len(rows))
	for _, row := range rows {
		wanted[row.Key] = row.Text
	}
	for _, setting := range settingsdomain.Settings() {
		if setting.State {
			continue
		}
		text, isWanted := wanted[setting.Key]
		old, isStored := stored[setting.Key]
		switch {
		case isWanted && (!isStored || old != text):
			if err := tx.Exec(upsertSetting, setting.Key, text).Error; err != nil {
				return fmt.Errorf("write setting %s: %w", setting.Key, err)
			}
		case !isWanted && isStored:
			if err := tx.Exec(deleteSetting, setting.Key).Error; err != nil {
				return fmt.Errorf("clear setting %s: %w", setting.Key, err)
			}
		}
	}
	return nil
}

// writeStateFlag sets a state flag: a row with true, no row for false.
func writeStateFlag(tx *gorm.DB, key string, isOn bool) error {
	if isOn {
		if err := tx.Exec(upsertSetting, key, "true").Error; err != nil {
			return fmt.Errorf("set state %s: %w", key, err)
		}
		return nil
	}
	if err := tx.Exec(deleteSetting, key).Error; err != nil {
		return fmt.Errorf("clear state %s: %w", key, err)
	}
	return nil
}

// readStateFlag reports whether the state flag has its true row.
func readStateFlag(tx *gorm.DB, key string) (bool, error) {
	var values []string
	if err := tx.Model(&models.Setting{}).Where("key = ?", key).Pluck("value", &values).Error; err != nil {
		return false, fmt.Errorf("read state %s: %w", key, err)
	}
	return len(values) > 0 && values[0] == "true", nil
}

var _ settingsdomain.UserClientStore = (*SettingsRepository)(nil)

// SaveUserClientLogin implements settings.UserClientStore: the credentials of the account and the configured flag, in
// one transaction.
func (repository *SettingsRepository) SaveUserClientLogin(ctx context.Context, apiID int32, apiHash string) error {
	if strings.TrimSpace(apiHash) == settingsdomain.SecretMask {
		return fmt.Errorf("the api hash is the keep-mask")
	}
	var credentials settingsdomain.Config
	credentials.Inbox.UserClientAPIID, credentials.Inbox.UserClientAPIHash = &apiID, apiHash
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, key := range []string{settingsdomain.KeyUserClientAPIID, settingsdomain.KeyUserClientAPIHash} {
			setting, _ := settingsdomain.LookupSetting(key)
			text, isStored, err := setting.Encode(credentials)
			if err != nil {
				return fmt.Errorf("encode %w", err)
			}
			if !isStored {
				if err := tx.Exec(deleteSetting, key).Error; err != nil {
					return fmt.Errorf("clear setting %s: %w", key, err)
				}
				continue
			}
			if err := tx.Exec(upsertSetting, key, text).Error; err != nil {
				return fmt.Errorf("write setting %s: %w", key, err)
			}
		}
		return writeStateFlag(tx, settingsdomain.KeyUserClientConfigured, true)
	})
}

// DisableUserClient implements settings.UserClientStore: it clears the configured flag and keeps the credentials.
func (repository *SettingsRepository) DisableUserClient(ctx context.Context) error {
	return writeStateFlag(repository.db.WithContext(ctx), settingsdomain.KeyUserClientConfigured, false)
}
