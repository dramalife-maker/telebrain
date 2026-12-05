package files

import "gorm.io/gorm"

// Migrate1796480000 of the memory columns
type Migrate1796480000 struct {
}

// GetDescription of Migrate
func (*Migrate1796480000) GetDescription() string {
	return "memories 加 title、tag、expires_at、source_advice_id（皆可為空，不回填）"
}

// Up adds the columns unless they exist. expires_at is a 'YYYY-MM-DD' day in Taiwan time; source_advice_id has no
// foreign key, so a memory outlives its advice. The date check must use IS: date() is NULL for text that is no date,
// and a CHECK passes on NULL.
func (*Migrate1796480000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return ensureColumns(tx, []columnDefinition{
			{table: "memories", column: "title", definition: "TEXT CHECK (title IS NULL OR length(title) BETWEEN 1 AND 60)"},
			{table: "memories", column: "tag", definition: "TEXT CHECK (tag IS NULL OR length(tag) BETWEEN 1 AND 30)"},
			{table: "memories", column: "expires_at", definition: "TEXT CHECK (expires_at IS NULL OR (length(expires_at) = 10 AND date(expires_at) IS expires_at))"},
			{table: "memories", column: "source_advice_id", definition: "INTEGER"},
		})
	})
}
