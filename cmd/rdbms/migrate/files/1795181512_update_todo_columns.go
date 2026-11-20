package files

import (
	"gorm.io/gorm"
)

// Migrate1795181512 of the columns of the todo tables
type Migrate1795181512 struct {
}

// todoColumns lists the columns added to the todo tables after the todos rebuild.
var todoColumns = []columnDefinition{
	{"todos", "title", "TEXT NOT NULL DEFAULT ''"},
	{"todos", "type_id", "INTEGER"},
	{"todos", "start_at", "TEXT"},
	{"todos", "completed_at", "TEXT"},
	{"todos", "source_type", "TEXT"},
	{"todos", "source", "TEXT"},
	{"todos", "params", "TEXT"},
	{"todo_types", "connector_id", "INTEGER"},
	{"todo_types", "ai_instruction", "TEXT NOT NULL DEFAULT ''"},
	{"todo_connectors", "params", "TEXT NOT NULL DEFAULT '[]'"},
}

// GetDescription of Migrate
func (*Migrate1795181512) GetDescription() string { return "補上待辦相關資料表的欄位" }

// Up of Migration
func (*Migrate1795181512) Up(db *gorm.DB) error {
	return ensureColumns(db, todoColumns)
}
