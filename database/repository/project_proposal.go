package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/domain/project"

	"gorm.io/gorm"
)

// ProjectProposalRepository stores the project_proposals table.
type ProjectProposalRepository struct {
	db *gorm.DB
}

var _ project.ProposalRepository = (*ProjectProposalRepository)(nil)

// NewProjectProposalRepository creates the repository on db.
func NewProjectProposalRepository(db *gorm.DB) *ProjectProposalRepository {
	return &ProjectProposalRepository{db: db}
}

// HasPending implements project.ProposalRepository.
func (repository *ProjectProposalRepository) HasPending(ctx context.Context, name string) (bool, error) {
	var count int64
	err := repository.db.WithContext(ctx).Raw(`SELECT count(*) FROM project_proposals WHERE status = 'pending' AND lower(name) = lower(?)`, name).Scan(&count).Error
	if err != nil {
		return false, fmt.Errorf("look for a pending project proposal: %w", err)
	}
	return count > 0, nil
}

// Add implements project.ProposalRepository.
func (repository *ProjectProposalRepository) Add(ctx context.Context, proposal project.Proposal, at time.Time) (int64, error) {
	var id int64
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO project_proposals (name, path, description, reason, created_at) VALUES (?, ?, ?, ?, ?)`,
			proposal.Name, proposal.Path, proposal.Description, proposal.Reason, stamp(at)).Error; err != nil {
			return err
		}
		return tx.Raw(`SELECT last_insert_rowid()`).Scan(&id).Error
	})
	if err != nil {
		return 0, fmt.Errorf("store the project proposal: %w", err)
	}
	return id, nil
}
