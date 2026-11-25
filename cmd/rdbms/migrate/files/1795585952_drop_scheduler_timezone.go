package files

import (
	"gorm.io/gorm"
)

// Migrate1795585952 of the scheduler time zone setting, which no longer exists: Taiwan time is fixed
type Migrate1795585952 struct {
}

// TableName of Migrate
func (*Migrate1795585952) TableName() string { return "app_settings" }

// GetDescription of Migrate
func (*Migrate1795585952) GetDescription() string {
	return "app_settings 移除 scheduler_timezone（一律使用台灣時間）"
}

// Up of Migrate
func (*Migrate1795585952) Up(db *gorm.DB) error {
	return dropColumnIfExists(db, "app_settings", "scheduler_timezone")
}
