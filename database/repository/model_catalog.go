package repository

import (
	"context"
	"fmt"

	"telebrain/domain/modelcatalog"

	"gorm.io/gorm"
)

// ModelCatalogRepository stores the agent_models table.
type ModelCatalogRepository struct {
	db *gorm.DB
}

var _ modelcatalog.Repository = (*ModelCatalogRepository)(nil)

// NewModelCatalogRepository creates the repository.
func NewModelCatalogRepository(db *gorm.DB) *ModelCatalogRepository {
	return &ModelCatalogRepository{db: db}
}

type modelRow struct {
	ModelID string
	Label   string
	Source  string
	Enabled bool
}

// List implements modelcatalog.Repository.
func (repository *ModelCatalogRepository) List(ctx context.Context, profile string) ([]modelcatalog.Model, error) {
	var rows []modelRow
	if err := repository.db.WithContext(ctx).Raw("SELECT model_id, label, source, enabled FROM agent_models WHERE profile = ? ORDER BY rowid", profile).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list models of %s: %w", profile, err)
	}
	models := make([]modelcatalog.Model, 0, len(rows))
	for _, row := range rows {
		models = append(models, modelcatalog.Model{ID: row.ModelID, Label: row.Label, Source: row.Source, Enabled: row.Enabled})
	}
	return models, nil
}

// upsertCLIModel writes a source = cli row; a stored row is rewritten only when its label differs, and keeps enabled. A
// row of another source is never touched.
const upsertCLIModel = `INSERT INTO agent_models (profile, model_id, label, source) VALUES (?, ?, ?, 'cli')
	ON CONFLICT(profile, model_id) DO UPDATE SET label = excluded.label, fetched_at = datetime('now')
	WHERE agent_models.source = 'cli' AND agent_models.label != excluded.label`

// ReplaceCLIModels implements modelcatalog.Repository.
func (repository *ModelCatalogRepository) ReplaceCLIModels(ctx context.Context, profile string, models []modelcatalog.CLIModel) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var stored []string
		if err := tx.Raw("SELECT model_id FROM agent_models WHERE profile = ? AND source = 'cli'", profile).Scan(&stored).Error; err != nil {
			return fmt.Errorf("list the cli models of %s: %w", profile, err)
		}
		listed := make(map[string]struct{}, len(models))
		for _, model := range models {
			listed[model.ID] = struct{}{}
			if err := tx.Exec(upsertCLIModel, profile, model.ID, model.Label).Error; err != nil {
				return fmt.Errorf("write model %s of %s: %w", model.ID, profile, err)
			}
		}
		for _, id := range stored {
			if _, isListed := listed[id]; isListed {
				continue
			}
			if err := tx.Exec("DELETE FROM agent_models WHERE profile = ? AND model_id = ? AND source = 'cli'", profile, id).Error; err != nil {
				return fmt.Errorf("delete model %s of %s: %w", id, profile, err)
			}
		}
		return nil
	})
}

// SetEnabled implements modelcatalog.Repository.
func (repository *ModelCatalogRepository) SetEnabled(ctx context.Context, profile, modelID string, enabled bool) (bool, error) {
	result := repository.db.WithContext(ctx).Exec("UPDATE agent_models SET enabled = ? WHERE profile = ? AND model_id = ?", enabled, profile, modelID)
	if result.Error != nil {
		return false, fmt.Errorf("switch model %s of %s: %w", modelID, profile, result.Error)
	}
	return result.RowsAffected > 0, nil
}
