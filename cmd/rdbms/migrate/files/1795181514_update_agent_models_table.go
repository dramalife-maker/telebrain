package files

import (
	"fmt"

	"gorm.io/gorm"
)

const (
	seedProfile = "claude-code"
	seedSource  = "seed"
)

// Seeder1795181514 of agent_models
type Seeder1795181514 struct {
}

type modelSeed struct {
	id    string
	label string
}

// claudeCodeSeeds are the default models of the claude-code profile.
var claudeCodeSeeds = []modelSeed{
	{"haiku", "Haiku"},
	{"sonnet", "Sonnet"},
	{"opus", "Opus"},
	{"fable", "Fable"},
	{"claude-haiku-4-5", "Claude Haiku 4.5"},
	{"claude-sonnet-4-5", "Claude Sonnet 4.5"},
	{"claude-sonnet-4-6", "Claude Sonnet 4.6"},
	{"claude-sonnet-5", "Claude Sonnet 5"},
	{"claude-opus-4-6", "Claude Opus 4.6"},
	{"claude-opus-4-7", "Claude Opus 4.7"},
	{"claude-opus-4-8", "Claude Opus 4.8"},
	{"claude-opus-5", "Claude Opus 5"},
	{"claude-fable-5", "Claude Fable 5"},
}

// GetDescription of Seeder
func (*Seeder1795181514) GetDescription() string {
	return "更新 agent_models 資料表的預設模型"
}

// Up makes the seed rows of agent_models equal the default list: missing rows are inserted enabled,
// changed labels are updated, and rows that left the list are deleted. The enabled flag and the
// fetch time of rows that stay are kept; rows of other sources are untouched.
func (*Seeder1795181514) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var existing []struct {
			ModelID string
			Label   string
		}
		if err := tx.Raw("SELECT model_id, label FROM agent_models WHERE profile = ? AND source = ?", seedProfile, seedSource).Scan(&existing).Error; err != nil {
			return fmt.Errorf("list seed models: %w", err)
		}
		labels := make(map[string]string, len(existing))
		for _, row := range existing {
			labels[row.ModelID] = row.Label
		}

		wanted := make(map[string]bool, len(claudeCodeSeeds))
		for _, seed := range claudeCodeSeeds {
			wanted[seed.id] = true
			label, isStored := labels[seed.id]
			switch {
			case !isStored:
				err := tx.Exec("INSERT INTO agent_models (profile, model_id, label, source, enabled) VALUES (?, ?, ?, ?, 1)",
					seedProfile, seed.id, seed.label, seedSource).Error
				if err != nil {
					return fmt.Errorf("insert seed model %s: %w", seed.id, err)
				}
			case label != seed.label:
				err := tx.Exec("UPDATE agent_models SET label = ? WHERE profile = ? AND model_id = ? AND source = ?",
					seed.label, seedProfile, seed.id, seedSource).Error
				if err != nil {
					return fmt.Errorf("update seed model %s: %w", seed.id, err)
				}
			}
		}
		for _, row := range existing {
			if wanted[row.ModelID] {
				continue
			}
			err := tx.Exec("DELETE FROM agent_models WHERE profile = ? AND model_id = ? AND source = ?", seedProfile, row.ModelID, seedSource).Error
			if err != nil {
				return fmt.Errorf("delete retired seed model %s: %w", row.ModelID, err)
			}
		}
		return nil
	})
}
