// Package files holds the versioned migrations and seeders of the SQLite schema shared with the Rust implementation.
package files

import (
	"fmt"

	"gorm.io/gorm"
)

// columnDefinition is one column that older databases may lack.
type columnDefinition struct {
	table      string
	column     string
	definition string
}

func hasColumn(db *gorm.DB, table, column string) (bool, error) {
	var count int64
	err := db.Raw("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", table, column).Scan(&count).Error
	if err != nil {
		return false, fmt.Errorf("inspect %s.%s: %w", table, column, err)
	}
	return count > 0, nil
}

func ensureColumns(db *gorm.DB, definitions []columnDefinition) error {
	for _, definition := range definitions {
		exists, err := hasColumn(db, definition.table, definition.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		statement := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", definition.table, definition.column, definition.definition)
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("add column %s.%s: %w", definition.table, definition.column, err)
		}
	}
	return nil
}

func dropColumnIfExists(db *gorm.DB, table, column string) error {
	exists, err := hasColumn(db, table, column)
	if err != nil || !exists {
		return err
	}
	if err := db.Exec(fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", table, column)).Error; err != nil {
		return fmt.Errorf("drop column %s.%s: %w", table, column, err)
	}
	return nil
}

func tableExists(db *gorm.DB, name string) (bool, error) {
	var count int64
	err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&count).Error
	if err != nil {
		return false, fmt.Errorf("inspect table %s: %w", name, err)
	}
	return count > 0, nil
}
