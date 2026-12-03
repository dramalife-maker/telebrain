// Package dto holds the JSON bodies of the agent API.
package dto

// ListResponse is the body of GET /settings/api/agents.
type ListResponse struct {
	OK     bool    `json:"ok"`
	Agents []Agent `json:"agents"`
}

// Agent is one stored agent; Home is the folder HomeDir resolves to, DefaultHome the one a blank HomeDir resolves to.
type Agent struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	HomeDir          string  `json:"home_dir"`
	Home             string  `json:"home"`
	DefaultHome      string  `json:"default_home"`
	Projects         []int64 `json:"projects"`
	GitignoreWarning bool    `json:"gitignore_warning"`
}

// MemoryResponse is the body of GET /settings/api/agents/{id}/memory.
type MemoryResponse struct {
	OK      bool   `json:"ok"`
	Content string `json:"content"`
}

// SaveMemoryRequest is the body of PUT /settings/api/agents/{id}/memory; Content must be carried.
type SaveMemoryRequest struct {
	Content *string `json:"content"`
}

// OKResponse is the body of a successful save.
type OKResponse struct {
	OK bool `json:"ok"`
}

// SkillsResponse is the body of GET /settings/api/agents/{id}/skills.
type SkillsResponse struct {
	OK     bool    `json:"ok"`
	Skills []Skill `json:"skills"`
}

// Skill is one skill of a home; Root (claude or agents) and Folder name it in the skill API, Path is its SKILL.md.
type Skill struct {
	Root        string `json:"root"`
	Folder      string `json:"folder"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
}

// SkillResponse is the body of a created or saved skill.
type SkillResponse struct {
	OK    bool  `json:"ok"`
	Skill Skill `json:"skill"`
}

// SkillFileResponse is the body of GET /settings/api/agents/{id}/skills/{root}/{folder}; Body is the text after the
// frontmatter.
type SkillFileResponse struct {
	OK    bool   `json:"ok"`
	Skill Skill  `json:"skill"`
	Body  string `json:"body"`
}

// SaveSkillRequest is the body that creates or saves a skill.
type SaveSkillRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Body        string `json:"body"`
}
