// Package query holds the project read use cases.
package query

import (
	"context"
	"fmt"

	"telebrain/domain/project"
)

// ListProjects lists every project.
type ListProjects struct {
	repository project.Repository
}

// NewListProjects creates the query.
func NewListProjects(repository project.Repository) *ListProjects {
	return &ListProjects{repository: repository}
}

// Handle returns every project, enabled or not, ordered by name.
func (query *ListProjects) Handle(ctx context.Context) ([]project.Project, error) {
	projects, err := query.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}
