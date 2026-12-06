package files

import "gorm.io/gorm"

// Migrate1796540000 of the automatic asking columns
type Migrate1796540000 struct {
}

// GetDescription of Migrate
func (*Migrate1796540000) GetDescription() string {
	return "自動詢問：inbox_whitelist 加 allow_auto_ask，inbox_advice_batches 加 auto_ask_fingerprint、owner_acted_at"
}

// Up adds the columns unless they exist. auto_ask_fingerprint is the content fingerprint an automatic question was last
// attempted for; owner_acted_at is the time of the last change the owner made to an advice that leaves no row of its own
// (kind, adopting or keeping a proposal), +08:00.
func (*Migrate1796540000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return ensureColumns(tx, []columnDefinition{
			{table: "inbox_whitelist", column: "allow_auto_ask", definition: "INTEGER NOT NULL DEFAULT 0 CHECK (allow_auto_ask IN (0, 1))"},
			{table: "inbox_advice_batches", column: "auto_ask_fingerprint", definition: "TEXT"},
			{table: "inbox_advice_batches", column: "owner_acted_at", definition: "TEXT CHECK (owner_acted_at IS NULL OR owner_acted_at GLOB " + instantFormat + ")"},
		})
	})
}
