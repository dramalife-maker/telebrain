// Package files holds the versioned migrations and seeders of the SQLite schema shared with the Rust implementation.
package files

import (
	"fmt"
	"slices"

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

// ensureColumnsUnlessKeyValue is ensureColumns that leaves out the app_settings columns when that table is already the
// key-value table, which has no such columns.
func ensureColumnsUnlessKeyValue(db *gorm.DB, definitions []columnDefinition) error {
	isKeyValue, err := hasColumn(db, "app_settings", "key")
	if err != nil {
		return err
	}
	if isKeyValue {
		definitions = slices.DeleteFunc(slices.Clone(definitions), func(definition columnDefinition) bool { return definition.table == "app_settings" })
	}
	return ensureColumns(db, definitions)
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

// instantColumn is a text column that holds an instant.
type instantColumn struct{ table, column string }

// rewriteInstants rewrites the text of the columns to Taiwan time with +08:00; text without an offset is UTC.
// Empty, NULL, unparsable and already converted text is left alone, so it is safe to run repeatedly.
func rewriteInstants(db *gorm.DB, columns []instantColumn) error {
	for _, target := range columns {
		statement := fmt.Sprintf(
			`UPDATE %[1]s SET %[2]s = strftime('%%Y-%%m-%%d %%H:%%M:%%S', %[2]s, '+8 hours') || '+08:00'
			 WHERE %[2]s IS NOT NULL AND %[2]s != '' AND %[2]s NOT LIKE '%%+08:00'
			   AND strftime('%%Y-%%m-%%d %%H:%%M:%%S', %[2]s, '+8 hours') IS NOT NULL`,
			target.table, target.column,
		)
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("rewrite %s.%s: %w", target.table, target.column, err)
		}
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
