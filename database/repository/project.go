package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"telebrain/database/models"
	"telebrain/domain/project"

	"gorm.io/gorm"
)

// ProjectRepository stores the projects table.
type ProjectRepository struct {
	db *gorm.DB
}

var _ project.Repository = (*ProjectRepository)(nil)

// NewProjectRepository creates the repository.
func NewProjectRepository(db *gorm.DB) *ProjectRepository { return &ProjectRepository{db: db} }

// List implements project.Repository.
func (repository *ProjectRepository) List(ctx context.Context) ([]project.Project, error) {
	var rows []models.Project
	if err := repository.db.WithContext(ctx).Order("name").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	projects := make([]project.Project, 0, len(rows))
	for _, row := range rows {
		projects = append(projects, toProject(row))
	}
	return projects, nil
}

// Get implements project.Repository.
func (repository *ProjectRepository) Get(ctx context.Context, id int64) (*project.Project, error) {
	return repository.first(ctx, "id = ?", id)
}

// Find implements project.Repository.
func (repository *ProjectRepository) Find(ctx context.Context, name string) (*project.Project, error) {
	return repository.first(ctx, "lower(name) = lower(?)", name)
}

func (repository *ProjectRepository) first(ctx context.Context, condition string, argument any) (*project.Project, error) {
	var rows []models.Project
	if err := repository.db.WithContext(ctx).Where(condition, argument).Limit(1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read project: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	found := toProject(rows[0])
	return &found, nil
}

// Create implements project.Repository.
func (repository *ProjectRepository) Create(ctx context.Context, draft project.Draft, at time.Time) (int64, error) {
	row := toRow(draft)
	row.CreatedAt = models.Time{Time: at}
	if err := repository.db.WithContext(ctx).Create(&row).Error; err != nil {
		return 0, translateProjectWriteError(err, draft.Name)
	}
	return row.ID, nil
}

// Update implements project.Repository.
func (repository *ProjectRepository) Update(ctx context.Context, id int64, draft project.Draft) error {
	row := toRow(draft)
	result := repository.db.WithContext(ctx).Model(&models.Project{}).Where("id = ?", id).Select(
		"Name", "Path", "Aliases", "Writable", "Description", "Enabled", "SystemPrompt",
	).Updates(&row)
	if result.Error != nil {
		return translateProjectWriteError(result.Error, draft.Name)
	}
	if result.RowsAffected == 0 {
		return project.NotFoundID(id)
	}
	return nil
}

// Delete implements project.Repository.
func (repository *ProjectRepository) Delete(ctx context.Context, id int64) error {
	result := repository.db.WithContext(ctx).Delete(&models.Project{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete project: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return project.NotFoundID(id)
	}
	return nil
}

// SetWritable implements project.Repository.
func (repository *ProjectRepository) SetWritable(ctx context.Context, name string, writable bool) error {
	result := repository.db.WithContext(ctx).Model(&models.Project{}).Where("lower(name) = lower(?)", name).Update("writable", writable)
	if result.Error != nil {
		return fmt.Errorf("set project writable: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return project.NotFoundName(name)
	}
	return nil
}

// SetSystemPrompt implements project.Repository.
func (repository *ProjectRepository) SetSystemPrompt(ctx context.Context, name string, prompt *string) error {
	result := repository.db.WithContext(ctx).Model(&models.Project{}).Where("lower(name) = lower(?)", name).
		Update("system_prompt", prompt)
	if result.Error != nil {
		return fmt.Errorf("set project system prompt: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return project.NotFoundName(name)
	}
	return nil
}

func translateProjectWriteError(err error, name string) error {
	if strings.Contains(err.Error(), uniqueViolationText) {
		return project.DuplicateName(name)
	}
	return fmt.Errorf("write project: %w", err)
}

func toProject(row models.Project) project.Project {
	var aliases []string
	if err := json.Unmarshal([]byte(row.Aliases), &aliases); err != nil {
		aliases = nil
	}
	return project.Project{
		ID: row.ID, Name: row.Name, Path: row.Path, Aliases: aliases, Writable: row.Writable, Enabled: row.Enabled,
		Description: row.Description, SystemPrompt: row.SystemPrompt,
	}
}

func toRow(draft project.Draft) models.Project {
	encoded, err := json.Marshal(draft.Aliases)
	if err != nil || draft.Aliases == nil {
		encoded = []byte("[]")
	}
	return models.Project{
		Name: draft.Name, Path: draft.Path, Aliases: string(encoded), Writable: draft.Writable, Enabled: draft.Enabled,
		Description: draft.Description, SystemPrompt: draft.SystemPrompt,
	}
}
