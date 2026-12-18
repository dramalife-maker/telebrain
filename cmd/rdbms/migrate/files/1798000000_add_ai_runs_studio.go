package files

import "gorm.io/gorm"

// Migrate1798000000 of the studio of an AI turn
type Migrate1798000000 struct {
}

// GetDescription of Migrate
func (*Migrate1798000000) GetDescription() string {
	return "ai_runs 新增 studio_id、studio_name：工作室回合記下它的工作室"
}

// Up adds the columns that are not there yet. studio_id has no foreign key and studio_name is the name when the turn
// ran; both are NULL for a turn of no studio.
func (*Migrate1798000000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return ensureColumns(tx, []columnDefinition{
			{table: "ai_runs", column: "studio_id", definition: "INTEGER"},
			{table: "ai_runs", column: "studio_name", definition: "TEXT CHECK (studio_name IS NULL OR studio_name <> '')"},
		})
	})
}
