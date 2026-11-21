package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1795181515 of the time columns
type Migrate1795181515 struct {
}

// instantColumns hold instants; text without an offset is UTC.
var instantColumns = []struct{ table, column string }{
	{"todos", "completed_at"},
	{"todos", "created_at"},
	{"todos", "updated_at"},
	{"memories", "created_at"},
	{"memories", "updated_at"},
	{"sessions", "updated_at"},
}

// wallClockColumns hold a Taiwan date or Taiwan date with a time; text without an offset is Taiwan time.
var wallClockColumns = []string{"due_at", "start_at"}

// GetDescription of Migrate
func (*Migrate1795181515) GetDescription() string {
	return "時間欄位改寫成台灣時間加 +08:00"
}

// Up rewrites the time text of the tables the Go side reads to Taiwan time with +08:00; it is safe to run repeatedly.
func (*Migrate1795181515) Up(db *gorm.DB) error {
	for _, target := range instantColumns {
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
	for _, column := range wallClockColumns {
		statement := fmt.Sprintf(
			`UPDATE todos SET %[1]s = replace(%[1]s, 'T', ' ') || CASE length(%[1]s) WHEN 16 THEN ':00' ELSE '' END || '+08:00'
			 WHERE %[1]s IS NOT NULL AND length(%[1]s) IN (16, 19)`,
			column,
		)
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("rewrite todos.%s: %w", column, err)
		}
	}
	return nil
}
