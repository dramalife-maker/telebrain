package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1795181516 of the agents table profile constraint
type Migrate1795181516 struct {
}

// agentProfileCheck is the profile constraint of the agents table.
const agentProfileCheck = `CHECK (profile IN ('claude-code', 'cursor', 'codex', 'agy', 'kiro'))`

// GetDescription of Migrate
func (*Migrate1795181516) GetDescription() string {
	return "agents.profile 加上允許值的 CHECK 約束"
}

// Up rebuilds agents with the profile constraint in one transaction; an agents table without a profile column or that already has it is left alone,
// and a row whose profile is not allowed fails the migration.
func (*Migrate1795181516) Up(db *gorm.DB) error {
	hasProfile, err := hasColumn(db, "agents", "profile")
	if err != nil || !hasProfile {
		return err
	}
	var createSQL string
	result := db.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'agents'").Scan(&createSQL)
	if result.Error != nil {
		return fmt.Errorf("read agents definition: %w", result.Error)
	}
	if result.RowsAffected == 0 || strings.Contains(createSQL, "'agy'") {
		return nil
	}

	return db.Transaction(func(tx *gorm.DB) error {
		statements := []string{
			`CREATE TABLE agents_new (
				name       TEXT    PRIMARY KEY,
				profile    TEXT    NOT NULL ` + agentProfileCheck + `,
				command    TEXT    NOT NULL DEFAULT '',
				args_json  TEXT,
				model      TEXT,
				effort     TEXT,
				good_at    TEXT    NOT NULL DEFAULT '',
				enabled    INTEGER NOT NULL DEFAULT 1
			)`,
			`INSERT INTO agents_new (name, profile, command, args_json, model, effort, good_at, enabled)
			 SELECT name, profile, command, args_json, model, effort, good_at, enabled FROM agents`,
			`DROP TABLE agents`,
			`ALTER TABLE agents_new RENAME TO agents`,
		}
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("rebuild agents: %w", err)
			}
		}
		return nil
	})
}
