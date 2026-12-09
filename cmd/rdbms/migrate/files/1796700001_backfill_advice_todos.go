package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796700001 of the advice todo links of a todo_ref that starts with #
type Migrate1796700001 struct {
}

// GetDescription of Migrate
func (*Migrate1796700001) GetDescription() string {
	return "補回填 inbox_advice_todos：todo_ref 帶前導 # 的建議"
}

// Up links the advice whose todo_ref names a todo with a leading #, which databases that ran 1796700000 before it
// accepted them skipped, and sets todo_ref of every advice whose latest link differs from it to that latest link. It adds
// only the links that are missing and changes no other column: an advice whose todo is already closed stays as it is.
func (*Migrate1796700001) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			backfillAdviceTodos,
			`UPDATE inbox_advice_batches
				SET todo_ref = (SELECT CAST(max(todo_id) AS TEXT) FROM inbox_advice_todos WHERE advice_id = inbox_advice_batches.id)
				WHERE EXISTS (SELECT 1 FROM inbox_advice_todos WHERE advice_id = inbox_advice_batches.id)
				AND todo_ref IS NOT (SELECT CAST(max(todo_id) AS TEXT) FROM inbox_advice_todos WHERE advice_id = inbox_advice_batches.id)`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("backfill inbox_advice_todos: %w", err)
			}
		}
		return nil
	})
}
