package files

import (
	_ "embed"
	"fmt"

	"gorm.io/gorm"
)

//go:embed schema.sql
var schemaSQL string

// Migrate1795181508 of the initial schema
type Migrate1795181508 struct {
}

// GetDescription of Migrate
func (*Migrate1795181508) GetDescription() string {
	return "建立初始 schema（與 Rust 版相同的資料表）"
}

// Up of Migration
func (*Migrate1795181508) Up(db *gorm.DB) error {
	if err := db.Exec(schemaSQL).Error; err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}
