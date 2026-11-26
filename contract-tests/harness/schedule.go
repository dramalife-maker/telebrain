package harness

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/internal/mcpclient"
)

// ScheduleSpec is the body shared by MCP schedule_add and POST /api/schedules.
type ScheduleSpec struct {
	Title           string
	Kind            string
	Prompt          string
	Cron            string
	IsRecurring     bool
	Sphere          string
	ChatID          string
	MessageThreadID string
	AgentType       string
	AgentModel      string
	Project         string
}

// Schedule is a schedules row as returned by GET /api/schedules/{id}.
type Schedule struct {
	ID              int64   `json:"id"`
	Title           string  `json:"title"`
	Kind            string  `json:"kind"`
	Prompt          string  `json:"prompt"`
	Cron            string  `json:"cron"`
	IsRecurring     bool    `json:"is_recurring"`
	NextRun         *string `json:"next_run"`
	Status          string  `json:"status"`
	ChatID          string  `json:"chat_id"`
	MessageThreadID *string `json:"message_thread_id"`
	Sphere          string  `json:"sphere"`
	ProjectID       *int64  `json:"project_id"`
	AgentType       *string `json:"agent_type"`
	AgentModel      *string `json:"agent_model"`
	TemplateID      *int64  `json:"template_id"`
	PausedAt        *string `json:"paused_at"`
	LastRunAt       *string `json:"last_run_at"`
	LastResult      *string `json:"last_result"`
	LastError       *string `json:"last_error"`
}

// ScheduleSummary is a row from GET /api/schedules (no prompt).
type ScheduleSummary struct {
	ID              int64   `json:"id"`
	Title           string  `json:"title"`
	Kind            string  `json:"kind"`
	Cron            string  `json:"cron"`
	IsRecurring     bool    `json:"is_recurring"`
	NextRun         *string `json:"next_run"`
	Status          string  `json:"status"`
	ChatID          string  `json:"chat_id"`
	MessageThreadID *string `json:"message_thread_id"`
	Sphere          string  `json:"sphere"`
	ProjectName     *string `json:"project_name"`
	AgentType       *string `json:"agent_type"`
	AgentModel      *string `json:"agent_model"`
	TemplateID      *int64  `json:"template_id"`
	PausedAt        *string `json:"paused_at"`
	LastRunAt       *string `json:"last_run_at"`
	LastResult      *string `json:"last_result"`
	LastError       *string `json:"last_error"`
}

// DefaultStaticSchedule builds a personal static schedule for the instance home chat.
func (instance *Instance) DefaultStaticSchedule(title, prompt, cron string, recurring bool) ScheduleSpec {
	return ScheduleSpec{
		Title: title, Kind: "static", Prompt: prompt, Cron: cron,
		IsRecurring: recurring, Sphere: "personal", ChatID: strconv.FormatInt(instance.ChatID, 10),
	}
}

// DefaultAgentSchedule builds a personal agent schedule for the instance home chat.
func (instance *Instance) DefaultAgentSchedule(title, prompt, cron, agentType string, recurring bool) ScheduleSpec {
	return ScheduleSpec{
		Title: title, Kind: "agent", Prompt: prompt, Cron: cron,
		IsRecurring: recurring, Sphere: "personal", ChatID: strconv.FormatInt(instance.ChatID, 10),
		AgentType: agentType,
	}
}

func (spec ScheduleSpec) asMap() map[string]any {
	body := map[string]any{
		"title": spec.Title, "kind": spec.Kind, "prompt": spec.Prompt,
		"cron": spec.Cron, "is_recurring": spec.IsRecurring, "sphere": spec.Sphere,
		"chat_id": spec.ChatID,
	}
	if spec.MessageThreadID != "" {
		body["message_thread_id"] = spec.MessageThreadID
	}
	if spec.AgentType != "" {
		body["agent_type"] = spec.AgentType
	}
	if spec.AgentModel != "" {
		body["agent_model"] = spec.AgentModel
	}
	if spec.Project != "" {
		body["project"] = spec.Project
	}
	return body
}

// CreateSchedule posts a schedule through the console API and returns the created row.
func (instance *Instance) CreateSchedule(ctx context.Context, t testing.TB, spec ScheduleSpec) Schedule {
	t.Helper()
	var decoded struct {
		OK       bool     `json:"ok"`
		Schedule Schedule `json:"schedule"`
		Error    string   `json:"error"`
	}
	response := instance.Console.Call(ctx, t, http.MethodPost, "/api/schedules", spec.asMap())
	response.DecodeJSON(t, &decoded)
	if response.Status != http.StatusCreated || !decoded.OK {
		t.Fatalf("POST /api/schedules: HTTP %d ok=%v error=%q body=%s", response.Status, decoded.OK, decoded.Error, response.Body)
	}
	return decoded.Schedule
}

// CreateScheduleExpectError posts a schedule and expects HTTP 400 with an error string.
func (instance *Instance) CreateScheduleExpectError(ctx context.Context, t testing.TB, spec ScheduleSpec) string {
	t.Helper()
	var decoded struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	response := instance.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/schedules", spec.asMap())
	response.DecodeJSON(t, &decoded)
	if decoded.Error == "" {
		t.Fatalf("expected error body, got %s", response.Body)
	}
	return decoded.Error
}

// GetSchedule returns GET /api/schedules/{id}.
func (instance *Instance) GetSchedule(ctx context.Context, t testing.TB, id int64) Schedule {
	t.Helper()
	var decoded struct {
		OK       bool     `json:"ok"`
		Schedule Schedule `json:"schedule"`
	}
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, fmt.Sprintf("/api/schedules/%d", id), nil).DecodeJSON(t, &decoded)
	return decoded.Schedule
}

// GetScheduleStatus returns the HTTP status of GET /api/schedules/{id}.
func (instance *Instance) GetScheduleStatus(ctx context.Context, t testing.TB, id int64) int {
	t.Helper()
	return instance.Console.Call(ctx, t, http.MethodGet, fmt.Sprintf("/api/schedules/%d", id), nil).Status
}

// ListSchedules returns GET /api/schedules with an optional status filter (empty = all).
func (instance *Instance) ListSchedules(ctx context.Context, t testing.TB, status string) []ScheduleSummary {
	t.Helper()
	path := "/api/schedules"
	if status != "" {
		path += "?status=" + status
	}
	var decoded struct {
		Schedules []ScheduleSummary `json:"schedules"`
	}
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, path, nil).DecodeJSON(t, &decoded)
	return decoded.Schedules
}

// PauseSchedule posts /api/schedules/{id}/pause.
func (instance *Instance) PauseSchedule(ctx context.Context, t testing.TB, id int64) {
	t.Helper()
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/schedules/%d/pause", id), nil)
}

// ResumeSchedule posts /api/schedules/{id}/resume and returns the JSON object.
func (instance *Instance) ResumeSchedule(ctx context.Context, t testing.TB, id int64) map[string]any {
	t.Helper()
	return instance.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/schedules/%d/resume", id), nil).DecodeObject(t)
}

// ResumeScheduleExpectError expects HTTP 400 from resume.
func (instance *Instance) ResumeScheduleExpectError(ctx context.Context, t testing.TB, id int64) string {
	t.Helper()
	var decoded struct {
		Error string `json:"error"`
	}
	instance.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, fmt.Sprintf("/api/schedules/%d/resume", id), nil).DecodeJSON(t, &decoded)
	return decoded.Error
}

// DeleteSchedule deletes /api/schedules/{id}.
func (instance *Instance) DeleteSchedule(ctx context.Context, t testing.TB, id int64) {
	t.Helper()
	instance.Console.Expect(ctx, t, http.StatusOK, http.MethodDelete, fmt.Sprintf("/api/schedules/%d", id), nil)
}

// PreviewSchedule posts /api/schedules/preview and returns next_run on success.
func (instance *Instance) PreviewSchedule(ctx context.Context, t testing.TB, cron string, recurring bool) (nextRun string, errText string, status int) {
	t.Helper()
	response := instance.Console.Call(ctx, t, http.MethodPost, "/api/schedules/preview", map[string]any{
		"cron": cron, "is_recurring": recurring,
	})
	var decoded struct {
		OK      bool   `json:"ok"`
		NextRun string `json:"next_run"`
		Error   string `json:"error"`
	}
	response.DecodeJSON(t, &decoded)
	return decoded.NextRun, decoded.Error, response.Status
}

// MCPScheduleAdd calls schedule_add and returns the tool text.
func (instance *Instance) MCPScheduleAdd(ctx context.Context, t testing.TB, client *mcpclient.Client, spec ScheduleSpec) string {
	t.Helper()
	return instance.CallTool(ctx, t, client, "schedule_add", spec.asMap())
}

// MCPScheduleExecute calls schedule_execute.
func (instance *Instance) MCPScheduleExecute(ctx context.Context, t testing.TB, client *mcpclient.Client, id int64) string {
	t.Helper()
	return instance.CallTool(ctx, t, client, "schedule_execute", map[string]any{"schedule_id": id})
}

// MCPScheduleGet calls schedule_get.
func (instance *Instance) MCPScheduleGet(ctx context.Context, t testing.TB, client *mcpclient.Client, id int64) string {
	t.Helper()
	return instance.CallTool(ctx, t, client, "schedule_get", map[string]any{"schedule_id": id})
}

// MCPScheduleList calls schedule_list.
func (instance *Instance) MCPScheduleList(ctx context.Context, t testing.TB, client *mcpclient.Client) string {
	t.Helper()
	return instance.CallTool(ctx, t, client, "schedule_list", map[string]any{})
}

// MCPScheduleEdit calls schedule_edit with the given fields.
func (instance *Instance) MCPScheduleEdit(ctx context.Context, t testing.TB, client *mcpclient.Client, id int64, fields map[string]any) string {
	t.Helper()
	arguments := map[string]any{"schedule_id": id}
	for key, value := range fields {
		arguments[key] = value
	}
	return instance.CallTool(ctx, t, client, "schedule_edit", arguments)
}

// MCPScheduleRemove calls schedule_remove.
func (instance *Instance) MCPScheduleRemove(ctx context.Context, t testing.TB, client *mcpclient.Client, id int64) string {
	t.Helper()
	return instance.CallTool(ctx, t, client, "schedule_remove", map[string]any{"schedule_id": id})
}

// MCPSchedulePause calls schedule_pause.
func (instance *Instance) MCPSchedulePause(ctx context.Context, t testing.TB, client *mcpclient.Client, id int64) string {
	t.Helper()
	return instance.CallTool(ctx, t, client, "schedule_pause", map[string]any{"schedule_id": id})
}

// MCPScheduleResume calls schedule_resume.
func (instance *Instance) MCPScheduleResume(ctx context.Context, t testing.TB, client *mcpclient.Client, id int64) string {
	t.Helper()
	return instance.CallTool(ctx, t, client, "schedule_resume", map[string]any{"schedule_id": id})
}

// WaitExactDelivered waits until chatID received a sendMessage/edit whose text equals want.
func (bot *FakeBot) WaitExactDelivered(t testing.TB, chatID int64, want string, timeout time.Duration) BotRequest {
	t.Helper()
	var found BotRequest
	Eventually(t, timeout, fmt.Sprintf("exact text to %d: %q", chatID, want), func() bool {
		for _, request := range bot.ListDelivered(chatID) {
			if request.Text() == want {
				found = request
				return true
			}
		}
		return false
	})
	return found
}

// CountExactDelivered counts delivered texts to chatID that equal want.
func (bot *FakeBot) CountExactDelivered(chatID int64, want string) int {
	count := 0
	for _, request := range bot.ListDelivered(chatID) {
		if request.Text() == want {
			count++
		}
	}
	return count
}

// AgentScheduleReplyRule makes the fake agent answer a schedule prompt by calling send_message.
func AgentScheduleReplyRule(match, chatID, text string) Rule {
	return Rule{Match: match, Actions: []Action{{
		Call: &Call{Tool: "send_message", Args: map[string]any{"chat_id": chatID, "text": text}},
	}}}
}

// AgentScheduleAskedReplyRule makes the fake agent ask permission with the given kind and title, then send the reply
// through send_message only when the ask was allowed.
func AgentScheduleAskedReplyRule(match, kind, title, chatID, text string) Rule {
	return Rule{Match: match, Actions: []Action{
		{Ask: &PermissionAsk{Kind: kind, Title: title}},
		{Call: &Call{Tool: "send_message", Args: map[string]any{"chat_id": chatID, "text": text}, RequireAllowed: true}},
	}}
}

// AgentScheduleFailRule makes the fake agent fail the schedule prompt turn.
func AgentScheduleFailRule(match, message string) Rule {
	return Rule{Match: match, Actions: []Action{{Fail: message}}}
}

// ParseScheduleIDFromMCP extracts the first "#N" schedule id from an MCP create/list line.
func ParseScheduleIDFromMCP(text string) (int64, bool) {
	index := strings.Index(text, "#")
	if index < 0 {
		return 0, false
	}
	rest := text[index+1:]
	var id int64
	for _, character := range rest {
		if character < '0' || character > '9' {
			break
		}
		id = id*10 + int64(character-'0')
	}
	return id, id > 0
}

// SetSchedulerConfig mutates config["scheduler"] with the poll interval.
func SetSchedulerConfig(pollIntervalSeconds int) func(map[string]any) {
	return func(config map[string]any) {
		scheduler, isObject := config["scheduler"].(map[string]any)
		if !isObject {
			scheduler = map[string]any{}
			config["scheduler"] = scheduler
		}
		if pollIntervalSeconds > 0 {
			scheduler["poll_interval_seconds"] = pollIntervalSeconds
		}
	}
}
