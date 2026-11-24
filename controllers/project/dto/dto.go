// Package dto holds the JSON bodies of the project API.
package dto

import "telebrain/domain/project"

// Project is a project as the console lists it.
type Project struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Aliases      []string `json:"aliases"`
	Writable     bool     `json:"writable"`
	Enabled      bool     `json:"enabled"`
	Description  string   `json:"description"`
	SystemPrompt *string  `json:"system_prompt"`
}

// ListResponse is the body of GET /api/projects.
type ListResponse struct {
	OK       bool      `json:"ok"`
	Projects []Project `json:"projects"`
}

// NewListResponse converts the stored projects.
func NewListResponse(projects []project.Project) ListResponse {
	result := make([]Project, 0, len(projects))
	for _, stored := range projects {
		aliases := stored.Aliases
		if aliases == nil {
			aliases = []string{}
		}
		result = append(result, Project{
			ID: stored.ID, Name: stored.Name, Path: stored.Path, Aliases: aliases, Writable: stored.Writable,
			Enabled: stored.Enabled, Description: stored.Description, SystemPrompt: stored.SystemPrompt,
		})
	}
	return ListResponse{OK: true, Projects: result}
}

// WriteRequest is the body of POST /api/projects and PUT /api/projects/{id}; an omitted writable is false and an
// omitted enabled is true.
type WriteRequest struct {
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Writable     *bool    `json:"writable"`
	Enabled      *bool    `json:"enabled"`
	Description  string   `json:"description"`
	Aliases      []string `json:"aliases"`
	SystemPrompt *string  `json:"system_prompt"`
}

// Draft converts the request to what is stored.
func (request WriteRequest) Draft() project.Draft {
	return project.Draft{
		Name: request.Name, Path: request.Path, Aliases: request.Aliases, Description: request.Description,
		Writable: request.Writable != nil && *request.Writable, Enabled: request.Enabled == nil || *request.Enabled,
		SystemPrompt: request.SystemPrompt,
	}
}

// CreateResponse is the body of a created project.
type CreateResponse struct {
	OK bool  `json:"ok"`
	ID int64 `json:"id"`
}

// OKResponse is the body of a successful update or delete.
type OKResponse struct {
	OK bool `json:"ok"`
}
