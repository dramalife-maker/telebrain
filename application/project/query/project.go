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

// FindProject finds a project by name.
type FindProject struct {
	repository project.Repository
}

// NewFindProject creates the query.
func NewFindProject(repository project.Repository) *FindProject {
	return &FindProject{repository: repository}
}

// Handle returns the enabled project whose name equals name regardless of letter case; a missing or disabled
// project is project.NotFoundName.
func (query *FindProject) Handle(ctx context.Context, name string) (project.Project, error) {
	found, err := query.repository.Find(ctx, name)
	if err != nil {
		return project.Project{}, fmt.Errorf("find project: %w", err)
	}
	if found == nil || !found.Enabled {
		return project.Project{}, project.NotFoundName(name)
	}
	return *found, nil
}

// GetProject reads a project by id.
type GetProject struct {
	repository project.Repository
}

// NewGetProject creates the query.
func NewGetProject(repository project.Repository) *GetProject {
	return &GetProject{repository: repository}
}

// Handle returns the project with id, enabled or not; a missing one is project.NotFoundID.
func (query *GetProject) Handle(ctx context.Context, id int64) (project.Project, error) {
	found, err := query.repository.Get(ctx, id)
	if err != nil {
		return project.Project{}, fmt.Errorf("get project: %w", err)
	}
	if found == nil {
		return project.Project{}, project.NotFoundID(id)
	}
	return *found, nil
}
