package files

import "gorm.io/gorm"

// Migrate1796900000 of the advice a followup was created from
type Migrate1796900000 struct {
}

// GetDescription of Migrate
func (*Migrate1796900000) GetDescription() string {
	return "followups 加 advice_id：在建議討論裡建立的 followup 記住來源建議"
}

// Up adds the column unless it exists; it is NULL for a followup made elsewhere and once its advice is deleted.
func (*Migrate1796900000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return ensureColumns(tx, []columnDefinition{
			{table: "followups", column: "advice_id", definition: "INTEGER REFERENCES inbox_advice_batches(id) ON DELETE SET NULL"},
		})
	})
}
