package harness

import (
	"context"
	"net/http"
	"strconv"
	"testing"
)

// Memory is a long-term memory row as the console API lists it.
type Memory struct {
	ID       int64
	Content  string
	ChatID   *string
	ThreadID *string
	IsGlobal bool
}

// SavedSession is a row of the sessions table as the console API lists it.
type SavedSession struct {
	ChatID       string
	ThreadID     *string
	ACPSessionID string
	Agent        string
	ProjectName  *string
	Summary      *string
}

// Project is a projects table row as the console API lists it.
type Project struct {
	ID           int64
	Name         string
	Path         string
	Description  string
	Aliases      []string
	Writable     bool
	Enabled      bool
	SystemPrompt *string
}

// ListMemories returns every stored memory in id order.
func (instance *Instance) ListMemories(ctx context.Context, t testing.TB) []Memory {
	t.Helper()
	type row struct {
		ID       int64   `json:"id"`
		Content  string  `json:"content"`
		ChatID   *string `json:"chat_id"`
		ThreadID *string `json:"message_thread_id"`
		IsGlobal bool    `json:"is_global"`
	}
	type response struct {
		Memories []row `json:"memories"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/memories", nil).DecodeJSON(t, &decoded)
	memories := make([]Memory, 0, len(decoded.Memories))
	for _, stored := range decoded.Memories {
		memories = append(memories, Memory(stored))
	}
	return memories
}

// AddMemory stores a memory through the console API and returns its id. An empty chatID writes a global memory.
func (instance *Instance) AddMemory(ctx context.Context, t testing.TB, content, chatID, threadID string) int64 {
	t.Helper()
	type request struct {
		Content  string `json:"content"`
		ChatID   string `json:"chat_id,omitempty"`
		ThreadID string `json:"message_thread_id,omitempty"`
	}
	type response struct {
		ID int64 `json:"id"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/memories",
		request{Content: content, ChatID: chatID, ThreadID: threadID}).DecodeJSON(t, &decoded)
	return decoded.ID
}

// ListSavedSessions returns the rows of the sessions table.
func (instance *Instance) ListSavedSessions(ctx context.Context, t testing.TB) []SavedSession {
	t.Helper()
	type row struct {
		ChatID       string  `json:"chat_id"`
		ThreadID     *string `json:"thread_id"`
		ACPSessionID string  `json:"acp_session_id"`
		Agent        string  `json:"agent"`
		ProjectName  *string `json:"project_name"`
		Summary      *string `json:"summary"`
	}
	type response struct {
		Sessions []row `json:"sessions"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/sessions", nil).DecodeJSON(t, &decoded)
	sessions := make([]SavedSession, 0, len(decoded.Sessions))
	for _, stored := range decoded.Sessions {
		sessions = append(sessions, SavedSession(stored))
	}
	return sessions
}

// AddProject creates an enabled project through the console API and returns its id.
func (instance *Instance) AddProject(ctx context.Context, t testing.TB, project ProjectSpec) int64 {
	t.Helper()
	type request struct {
		Name         string   `json:"name"`
		Path         string   `json:"path"`
		Description  string   `json:"description,omitempty"`
		Aliases      []string `json:"aliases,omitempty"`
		SystemPrompt string   `json:"system_prompt,omitempty"`
		Writable     bool     `json:"writable"`
		Enabled      bool     `json:"enabled"`
	}
	type response struct {
		ID int64 `json:"id"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/projects", request{
		Name: project.Name, Path: project.Path, Description: project.Description,
		Aliases: project.Aliases, SystemPrompt: project.SystemPrompt,
		Writable: project.Writable, Enabled: true,
	}).DecodeJSON(t, &decoded)
	return decoded.ID
}

// ListProjects returns every project row.
func (instance *Instance) ListProjects(ctx context.Context, t testing.TB) []Project {
	t.Helper()
	type row struct {
		ID           int64    `json:"id"`
		Name         string   `json:"name"`
		Path         string   `json:"path"`
		Description  string   `json:"description"`
		Aliases      []string `json:"aliases"`
		Writable     bool     `json:"writable"`
		Enabled      bool     `json:"enabled"`
		SystemPrompt *string  `json:"system_prompt"`
	}
	type response struct {
		Projects []row `json:"projects"`
	}
	var decoded response
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/projects", nil).DecodeJSON(t, &decoded)
	projects := make([]Project, 0, len(decoded.Projects))
	for _, stored := range decoded.Projects {
		projects = append(projects, Project(stored))
	}
	return projects
}

// ThreadText formats a thread number the way the sessions API reports it.
func ThreadText(threadID int64) string { return strconv.FormatInt(threadID, 10) }
