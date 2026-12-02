package files

import (
	"gorm.io/gorm"
)

// Migrate1796132200 of the dismissal of the next-steps checklist
type Migrate1796132200 struct {
}

// GetDescription of Migrate
func (*Migrate1796132200) GetDescription() string {
	return "app_settings 加 onboarding_checklist_dismissed（0／1，下一步清單是否已收起）"
}

// Up adds the column to app_settings unless it is there already or app_settings is the key-value table.
func (*Migrate1796132200) Up(db *gorm.DB) error {
	return ensureColumnsUnlessKeyValue(db, []columnDefinition{
		{"app_settings", "onboarding_checklist_dismissed", "INTEGER NOT NULL DEFAULT 0 CHECK (onboarding_checklist_dismissed IN (0, 1))"},
	})
}
