package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796700000 of the links between advice and todos
type Migrate1796700000 struct {
}

// GetDescription of Migrate
func (*Migrate1796700000) GetDescription() string {
	return "新增 inbox_advice_todos：建議與待辦一對多，並由 todo_ref 回填"
}

// backfillAdviceTodos links every advice to the todo its todo_ref names: the id of an existing todo, with or without a
// leading #. Any other reference, and one that names no todo, links nothing. It adds only what is missing.
const backfillAdviceTodos = `INSERT OR IGNORE INTO inbox_advice_todos (advice_id, todo_id, created_at)
	SELECT b.id, t.id, b.updated_at FROM inbox_advice_batches b
	JOIN todos t ON t.id = CAST(ltrim(b.todo_ref, '#') AS INTEGER)
	WHERE ltrim(b.todo_ref, '#') GLOB '[0-9]*' AND ltrim(b.todo_ref, '#') NOT GLOB '*[^0-9]*'
	ORDER BY b.id`

// Up creates the table unless it exists and links every advice to the todo its todo_ref names. An advice has any number
// of todos and a todo at most one advice; the rows go with either side. todo_ref stays as the latest linked todo, kept
// for display. See backfillAdviceTodos.
func (*Migrate1796700000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS inbox_advice_todos (
				advice_id  INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
				todo_id    INTEGER NOT NULL REFERENCES todos(id) ON DELETE CASCADE,
				created_at TEXT    NOT NULL,
				PRIMARY KEY (advice_id, todo_id),
				UNIQUE (todo_id)
			) WITHOUT ROWID`,
			backfillAdviceTodos,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create inbox_advice_todos: %w", err)
			}
		}
		return nil
	})
}
