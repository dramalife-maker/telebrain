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

// SetEnabled implements modelcatalog.Repository.
func (repository *ModelCatalogRepository) SetEnabled(ctx context.Context, profile, modelID string, enabled bool) (bool, error) {
	result := repository.db.WithContext(ctx).Exec("UPDATE agent_models SET enabled = ? WHERE profile = ? AND model_id = ?", enabled, profile, modelID)
	if result.Error != nil {
		return false, fmt.Errorf("switch model %s of %s: %w", modelID, profile, result.Error)
	}
	return result.RowsAffected > 0, nil
}
