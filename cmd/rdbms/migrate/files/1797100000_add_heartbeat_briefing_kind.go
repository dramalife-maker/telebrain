package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1797100000 of the briefing kind of the heartbeat notices
type Migrate1797100000 struct {
}

// GetDescription of Migrate
func (*Migrate1797100000) GetDescription() string {
	return "heartbeat_notices 的 kind 加 briefing：每日簡報一天只送一次"
}

const briefingNoticesTable = `CREATE TABLE heartbeat_notices (
	subject TEXT NOT NULL CHECK (subject <> ''),
	kind TEXT NOT NULL CHECK (kind IN ('due_soon','overdue','due_today','inbox_stale','stuck','preview','briefing')),
	last_notified_at TEXT NOT NULL CHECK (last_notified_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00'),
	PRIMARY KEY (subject, kind)
) WITHOUT ROWID`

// Up rebuilds heartbeat_notices with 'briefing' among the kinds and keeps every row; a table that already accepts it is
// left alone.
func (*Migrate1797100000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var definition string
		if err := tx.Raw(`SELECT ifnull(max(sql), '') FROM sqlite_master WHERE type = 'table' AND name = 'heartbeat_notices'`).Scan(&definition).Error; err != nil {
			return fmt.Errorf("read heartbeat_notices: %w", err)
		}
		if strings.Contains(definition, "'briefing'") {
			return nil
		}
		columns := []string{"subject", "kind", "last_notified_at"}
		return rebuildTable(tx, tableRebuild{table: "heartbeat_notices", create: briefingNoticesTable, columns: columns, selects: columns})
	})
}
