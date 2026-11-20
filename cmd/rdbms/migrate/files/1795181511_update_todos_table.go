package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1795181511 of todos
type Migrate1795181511 struct {
}

// TableName of Migrate
func (*Migrate1795181511) TableName() string { return "todos" }

// GetDescription of Migrate
func (*Migrate1795181511) GetDescription() string {
	return "todos 的狀態約束允許 doing（必要時重建資料表）"
}

// Up rebuilds todos when its status CHECK does not allow 'doing'. The rebuild copies the original
// six columns in one transaction; a todos table that allows 'doing' is left alone.
func (*Migrate1795181511) Up(db *gorm.DB) error {
	var createSQL string
	result := db.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'todos'").Scan(&createSQL)
	if result.Error != nil {
		return fmt.Errorf("read todos definition: %w", result.Error)
	}
	if result.RowsAffected == 0 || strings.Contains(createSQL, "'doing'") {
		return nil
	}

	return db.Transaction(func(tx *gorm.DB) error {
		statements := []string{
			`CREATE TABLE todos_new (
				id          INTEGER PRIMARY KEY,
				content     TEXT    NOT NULL,
				status      TEXT    NOT NULL DEFAULT 'open'
				            CHECK (status IN ('open', 'doing', 'done', 'cancelled')),
				due_at      TEXT,
				created_at  TEXT    NOT NULL DEFAULT (datetime('now')),
				updated_at  TEXT    NOT NULL DEFAULT (datetime('now'))
			)`,
			`INSERT INTO todos_new (id, content, status, due_at, created_at, updated_at)
			 SELECT id, content, status, due_at, created_at, updated_at FROM todos`,
			`DROP TABLE todos`,
			`ALTER TABLE todos_new RENAME TO todos`,
		}
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("rebuild todos: %w", err)
			}
		}
		return nil
	})
}
