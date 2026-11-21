// Package dto holds the JSON bodies of the schedule API.
package dto

import (
	"strconv"
	"time"

	"telebrain/domain/schedule"
)

// Schedule is a schedule as GET /api/schedules/{id} and the created response show it; times are UTC text.
type Schedule struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Kind        string  `json:"kind"`
	Prompt      string  `json:"prompt"`
	Cron        string  `json:"cron"`
	IsRecurring bool    `json:"is_recurring"`
	NextRun     *string `json:"next_run"`
	Status      string  `json:"status"`
	ChatID      string  `json:"chat_id"`
	ThreadID    *string `json:"message_thread_id"`
	Sphere      string  `json:"sphere"`
	ProjectID   *int64  `json:"project_id"`
	AgentType   *string `json:"agent_type"`
	AgentModel  *string `json:"agent_model"`
	PausedAt    *string `json:"paused_at"`
	LastRunAt   *string `json:"last_run_at"`
	LastResult  *string `json:"last_result"`
	LastError   *string `json:"last_error"`
}

// Summary is a schedule as the list shows it: no prompt, the project name instead of its id, and template_id kept as
// null for the console.
type Summary struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Kind        string  `json:"kind"`
	Cron        string  `json:"cron"`
	IsRecurring bool    `json:"is_recurring"`
	NextRun     *string `json:"next_run"`
	Status      string  `json:"status"`
	ChatID      string  `json:"chat_id"`
	ThreadID    *string `json:"message_thread_id"`
	Sphere      string  `json:"sphere"`
	ProjectName *string `json:"project_name"`
	AgentType   *string `json:"agent_type"`
	AgentModel  *string `json:"agent_model"`
	TemplateID  *int64  `json:"template_id"`
	PausedAt    *string `json:"paused_at"`
	LastRunAt   *string `json:"last_run_at"`
	LastResult  *string `json:"last_result"`
	LastError   *string `json:"last_error"`
}

func utcText(instant *time.Time) *string {
	if instant == nil {
		return nil
	}
	text := schedule.UTCText(*instant)
	return &text
}

func threadText(thread *int64) *string {
	if thread == nil {
		return nil
	}
	text := strconv.FormatInt(*thread, 10)
	return &text
}

// NewSchedule converts a stored schedule.
func NewSchedule(row schedule.Schedule) Schedule {
	return Schedule{
		ID: row.ID, Title: row.Title, Kind: row.Kind, Prompt: row.Prompt, Cron: row.Cron, IsRecurring: row.IsRecurring, NextRun: utcText(row.NextRun),
		Status: row.Status, ChatID: strconv.FormatInt(row.ChatID, 10), ThreadID: threadText(row.ThreadID), Sphere: row.Sphere, ProjectID: row.ProjectID,
		AgentType: row.AgentType, AgentModel: row.AgentModel, PausedAt: utcText(row.PausedAt), LastRunAt: utcText(row.LastRunAt),
		LastResult: row.LastResult, LastError: row.LastError,
	}
}

// NewSummary converts a stored schedule for the list.
func NewSummary(row schedule.Schedule) Summary {
	return Summary{
		ID: row.ID, Title: row.Title, Kind: row.Kind, Cron: row.Cron, IsRecurring: row.IsRecurring, NextRun: utcText(row.NextRun), Status: row.Status,
		ChatID: strconv.FormatInt(row.ChatID, 10), ThreadID: threadText(row.ThreadID), Sphere: row.Sphere, ProjectName: row.ProjectName,
		AgentType: row.AgentType, AgentModel: row.AgentModel, PausedAt: utcText(row.PausedAt), LastRunAt: utcText(row.LastRunAt),
		LastResult: row.LastResult, LastError: row.LastError,
	}
}

// ListQuery is the query of GET /api/schedules.
type ListQuery struct {
	Status string `query:"status"`
}

// ListResponse is the body of GET /api/schedules.
type ListResponse struct {
	OK        bool      `json:"ok"`
	Schedules []Summary `json:"schedules"`
}

// GetResponse is the body of GET /api/schedules/{id} and of a created schedule.
type GetResponse struct {
	OK       bool     `json:"ok"`
	Schedule Schedule `json:"schedule"`
}

// CreateRequest is the body of POST /api/schedules.
type CreateRequest struct {
	Title       string  `json:"title"`
	Kind        string  `json:"kind"`
	Prompt      string  `json:"prompt"`
	Cron        string  `json:"cron"`
	IsRecurring bool    `json:"is_recurring"`
	Sphere      string  `json:"sphere"`
	ChatID      string  `json:"chat_id"`
	ThreadID    *string `json:"message_thread_id"`
	AgentType   *string `json:"agent_type"`
	AgentModel  *string `json:"agent_model"`
	Project     *string `json:"project"`
}

// NewInput converts the request.
func (request CreateRequest) NewInput() schedule.NewInput {
	return schedule.NewInput{
		Title: request.Title, Kind: request.Kind, Prompt: request.Prompt, Cron: request.Cron, IsRecurring: request.IsRecurring, Sphere: request.Sphere,
		ChatID: request.ChatID, ThreadID: request.ThreadID, Project: request.Project, AgentType: request.AgentType, AgentModel: request.AgentModel,
	}
}

// PreviewRequest is the body of POST /api/schedules/preview; both fields are required.
type PreviewRequest struct {
	Cron        *string `json:"cron"`
	IsRecurring *bool   `json:"is_recurring"`
}

// PreviewResponse is the body of a rule preview.
type PreviewResponse struct {
	OK      bool   `json:"ok"`
	NextRun string `json:"next_run"`
}

// UpdateAgent is the agent part of an update.
type UpdateAgent struct {
	AgentType  string  `json:"agent_type"`
	AgentModel *string `json:"agent_model"`
	ProjectID  *int64  `json:"project_id"`
}

// UpdateRequest is the body of PUT /api/schedules/{id}: an agent part makes the schedule an agent schedule.
type UpdateRequest struct {
	Title       string       `json:"title"`
	Prompt      string       `json:"prompt"`
	Sphere      string       `json:"sphere"`
	ChatID      string       `json:"chat_id"`
	ThreadID    *string      `json:"message_thread_id"`
	Agent       *UpdateAgent `json:"agent"`
	Cron        *string      `json:"cron"`
	IsRecurring *bool        `json:"is_recurring"`
}

// OKResponse is the body of a successful write.
type OKResponse struct {
	OK bool `json:"ok"`
}

// ResumeResponse is the body of a resume.
type ResumeResponse struct {
	OK      bool    `json:"ok"`
	NextRun *string `json:"next_run"`
}
