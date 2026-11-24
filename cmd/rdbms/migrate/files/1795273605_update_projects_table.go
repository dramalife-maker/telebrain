package files

import (
	"gorm.io/gorm"
)

// Migrate1795273605 of the projects time column
type Migrate1795273605 struct {
}

// GetDescription of Migrate
func (*Migrate1795273605) GetDescription() string {
	return "projects.created_at 改寫成台灣時間加 +08:00"
}

// Up rewrites projects.created_at, which the Rust side wrote as UTC text without an offset, to Taiwan time with
// +08:00; it is safe to run repeatedly.
func (*Migrate1795273605) Up(db *gorm.DB) error {
	return rewriteInstants(db, []instantColumn{{"projects", "created_at"}})
}
