package schedule

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"telebrain/domain/agent"
)

// Schedule kinds, spheres, statuses and run results.
const (
	KindStatic = "static"
	KindAgent  = "agent"

	SpherePersonal = "personal"
	SphereWork     = "work"

	StatusActive = "active"
	StatusDone   = "done"

	ResultOK      = "ok"
	ResultFailed  = "failed"
	ResultSkipped = "skipped"
)

var (
	// Kinds and Spheres are the values the corresponding columns accept.
	Kinds   = []string{KindStatic, KindAgent}
	Spheres = []string{SpherePersonal, SphereWork}
)

// ExpiredMessage is the reason a paused one-time schedule cannot be resumed once its time has passed.
const ExpiredMessage = "這個一次性排程的時間已過，請先修改時間"

// Schedule is a stored schedule. A recurring schedule's Cron is a cron expression and a one-time schedule's a
// local time. ProjectName is filled by List only.
type Schedule struct {
	ID          int64
	Title       string
	Kind        string
	Prompt      string
	Cron        string
	IsRecurring bool
	NextRun     *time.Time
	Status      string
	ChatID      int64
	ThreadID    *int64
	Sphere      string
	ProjectID   *int64
	ProjectName *string
	AgentType   *string
	AgentModel  *string
	PausedAt    *time.Time
	LastRunAt   *time.Time
	LastResult  *string
	LastError   *string
}

// IsPaused reports whether the schedule is active but held.
func (schedule Schedule) IsPaused() bool { return schedule.PausedAt != nil }

// Draft is a validated new schedule.
type Draft struct {
	Title       string
	Kind        string
	Prompt      string
	Cron        string
	IsRecurring bool
	NextRun     time.Time
	Sphere      string
	ChatID      int64
	ThreadID    *int64
	ProjectID   *int64
	AgentType   *string
	AgentModel  *string
}

// Optional is a value of an update that may be left alone, set or, with a nil Value, cleared.
type Optional[T any] struct {
	Set   bool
	Value *T
}

// Some sets the value.
func Some[T any](value T) Optional[T] { return Optional[T]{Set: true, Value: &value} }

// Clear sets the column to NULL.
func Clear[T any]() Optional[T] { return Optional[T]{Set: true} }

// Update is a partial change of an active schedule; only the fields that are set are written.
type Update struct {
	Title       *string
	Kind        *string
	Prompt      *string
	Cron        *string
	IsRecurring *bool
	NextRun     *time.Time
	ChatID      *int64
	ThreadID    Optional[int64]
	Sphere      *string
	ProjectID   Optional[int64]
	AgentType   Optional[string]
	AgentModel  Optional[string]
}

// IsEmpty reports whether the update changes nothing.
func (update Update) IsEmpty() bool {
	return update.Title == nil && update.Kind == nil && update.Prompt == nil && update.Cron == nil && update.IsRecurring == nil &&
		update.NextRun == nil && update.ChatID == nil && !update.ThreadID.Set && update.Sphere == nil && !update.ProjectID.Set &&
		!update.AgentType.Set && !update.AgentModel.Set
}

// Advance is how a claimed schedule moves on: a recurring one to its next run, a one-time or broken one to done.
type Advance struct {
	NextRun time.Time
	IsDone  bool
}

// Repository stores the schedules.
type Repository interface {
	// Add stores a schedule, active and unpaused, and returns its id.
	Add(ctx context.Context, draft Draft, at time.Time) (int64, error)
	// Get returns the schedule, or nil.
	Get(ctx context.Context, id int64) (*Schedule, error)
	// List returns every schedule with its project name: active before done, next run ascending with unset last.
	List(ctx context.Context) ([]Schedule, error)
	// Update applies the set fields to an active schedule and reports whether a row changed.
	Update(ctx context.Context, id int64, update Update) (bool, error)
	// Pause holds an active, unpaused schedule at the given time and reports whether it did.
	Pause(ctx context.Context, id int64, at time.Time) (bool, error)
	// Resume releases a paused active schedule with its new next run and reports whether it did.
	Resume(ctx context.Context, id int64, next time.Time) (bool, error)
	// Delete removes the schedule whatever its status.
	Delete(ctx context.Context, id int64) (bool, error)
	// Cancel marks an active schedule done.
	Cancel(ctx context.Context, id int64) (bool, error)
	// Due returns the active, unpaused schedules whose next run is not after now, ordered by next run then id.
	Due(ctx context.Context, now time.Time) ([]Schedule, error)
	// Claim moves a due schedule on, only while it is still active, unpaused and due at expectedNext; it reports
	// whether this caller got it.
	Claim(ctx context.Context, id int64, expectedNext time.Time, advance Advance) (bool, error)
	// RecordRun stores the outcome of the latest run.
	RecordRun(ctx context.Context, id int64, at time.Time, result string, detail *string) error
}

// Settings are what scheduling needs from the application settings: Agents are the enabled agents a schedule may
// use and ConfiguredAgents every configured one.
type Settings struct {
	Agents           []string
	ConfiguredAgents []string
	AllowedChats     []int64
	PollInterval     time.Duration
	MaxLateness      time.Duration
}

// OutsideAllowlist is the text of a target chat that the settings do not allow.
const OutsideAllowlist = "chat_id 不在允許清單內"

// AllowsChat reports whether the chat, written as a decimal number, is one of the allowed chats.
func (settings Settings) AllowsChat(chatID string) bool {
	for _, allowed := range settings.AllowedChats {
		if strconv.FormatInt(allowed, 10) == chatID {
			return true
		}
	}
	return false
}

// ProjectLookup finds the projects a schedule can run in.
type ProjectLookup interface {
	// Find returns the id of the enabled project called name.
	Find(ctx context.Context, name string) (id int64, found bool, err error)
	// Names lists the enabled projects.
	Names(ctx context.Context) ([]string, error)
	// Exists reports whether a project with the id is registered, enabled or not.
	Exists(ctx context.Context, id int64) (bool, error)
}

// NewInput is a schedule as a user or the brain typed it.
type NewInput struct {
	Title       string
	Kind        string
	Prompt      string
	Cron        string
	IsRecurring bool
	Sphere      string
	ChatID      string
	ThreadID    *string
	Project     *string
	AgentType   *string
	AgentModel  *string
}

// ValidateNew checks a new schedule as the Rust implementation does and returns the draft to store; a rejected
// input is a *RuleError whose text is shown to the user as it is.
func ValidateNew(ctx context.Context, input NewInput, settings Settings, projects ProjectLookup, now time.Time) (Draft, error) {
	title, prompt, chat := strings.TrimSpace(input.Title), strings.TrimSpace(input.Prompt), strings.TrimSpace(input.ChatID)
	switch {
	case chat == "":
		return Draft{}, rejected("chat_id 不能是空的。")
	case title == "":
		return Draft{}, rejected("title 不能是空的。")
	case prompt == "":
		return Draft{}, rejected("prompt 不能是空的。")
	}
	cron, next, err := ValidateRule(input.Cron, input.IsRecurring, now)
	if err != nil {
		return Draft{}, err
	}
	if !contains(Kinds, input.Kind) {
		return Draft{}, rejected("kind 只能是 %s。", debugList(Kinds))
	}
	if !contains(Spheres, input.Sphere) {
		return Draft{}, rejected("sphere 只能是 %s。", debugList(Spheres))
	}
	chatID, err := strconv.ParseInt(chat, 10, 64)
	if err != nil {
		return Draft{}, rejected("chat_id 必須是整數。")
	}
	threadID, err := optionalIdentifier(input.ThreadID)
	if err != nil {
		return Draft{}, rejected("message_thread_id 必須是整數。")
	}
	draft := Draft{Title: title, Kind: input.Kind, Prompt: prompt, Cron: cron, IsRecurring: input.IsRecurring, NextRun: next, Sphere: input.Sphere, ChatID: chatID, ThreadID: threadID}
	if input.Kind == KindStatic {
		if input.AgentType != nil || input.AgentModel != nil || input.Project != nil {
			return Draft{}, rejected("kind=static 時不能設定 agent_type、agent_model 或 project。")
		}
		return draft, nil
	}
	if input.AgentType == nil || *input.AgentType == "" {
		return Draft{}, rejected("kind=agent 時必須指定 agent_type。")
	}
	if !contains(settings.Agents, *input.AgentType) {
		return Draft{}, rejected("沒有 %q 這個 agent。可用的是：%s", *input.AgentType, debugList(settings.Agents))
	}
	if input.AgentModel != nil && !agent.ValidModelValue(*input.AgentModel) {
		return Draft{}, rejected("agent_model %s。", agent.ModelValueRule)
	}
	draft.AgentType, draft.AgentModel = input.AgentType, input.AgentModel
	if input.Project != nil {
		projectID, err := ResolveProject(ctx, projects, *input.Project)
		if err != nil {
			return Draft{}, err
		}
		draft.ProjectID = &projectID
	}
	return draft, nil
}

// ResolveProject finds an enabled project by name; a blank or unknown name is a *RuleError.
func ResolveProject(ctx context.Context, projects ProjectLookup, name string) (int64, error) {
	if name == "" {
		return 0, rejected("要指定 project。先用 project_list 看有哪些。")
	}
	id, found, err := projects.Find(ctx, name)
	if err != nil {
		return 0, rejected("%s", err)
	}
	if found {
		return id, nil
	}
	names, _ := projects.Names(ctx)
	shown := "（一個都沒有）"
	if len(names) > 0 {
		shown = debugList(names)
	}
	return 0, rejected("沒有註冊過的專案叫 %q。有的是：%s", name, shown)
}

// optionalIdentifier reads a TEXT identifier that may be absent or blank.
func optionalIdentifier(text *string) (*int64, error) {
	if text == nil || strings.TrimSpace(*text) == "" {
		return nil, nil
	}
	value, err := strconv.ParseInt(strings.TrimSpace(*text), 10, 64)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// debugList formats names the way the Rust implementation prints a list of strings: ["a", "b"].
func debugList(names []string) string {
	quoted := make([]string, len(names))
	for index, name := range names {
		quoted[index] = strconv.Quote(name)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// DebugList is debugList for other packages that print the available agents the same way.
func DebugList(names []string) string { return debugList(names) }

const (
	promptListLimit = 60
	errorListLimit  = 80
)

// Line is the one-line summary of a schedule: its state, rule, next run (UTC), latest run, destination, agent and
// prompt. With truncate the prompt is cut to 60 characters.
func Line(row Schedule, truncate bool) string {
	state := ""
	switch {
	case row.Status != StatusActive:
		state = " [" + row.Status + "]"
	case row.IsPaused():
		state = " [paused]"
	}
	lastRun := ""
	if row.LastRunAt != nil && row.LastResult != nil {
		lastRun = fmt.Sprintf(" · 上次 %s UTC %s", UTCText(*row.LastRunAt), *row.LastResult)
		if row.LastError != nil && *row.LastError != "" {
			lastRun += "（" + errorPreview(*row.LastError) + "）"
		}
	}
	next := "未排定"
	if row.NextRun != nil {
		next = UTCText(*row.NextRun)
	}
	recurrence := "once"
	if row.IsRecurring {
		recurrence = "cron"
	}
	destination := fmt.Sprintf("chat=%d", row.ChatID)
	if row.ThreadID != nil {
		destination += fmt.Sprintf(" thread=%d", *row.ThreadID)
	}
	agent := ""
	if row.Kind == KindAgent {
		agent = " agent="
		if row.AgentType != nil {
			agent += *row.AgentType
		}
		if row.AgentModel != nil {
			agent += " model=" + *row.AgentModel
		}
		if row.ProjectID != nil {
			agent += fmt.Sprintf(" project_id=%d", *row.ProjectID)
		}
	}
	prompt := row.Prompt
	if runes := []rune(prompt); truncate && len(runes) > promptListLimit {
		prompt = string(runes[:promptListLimit]) + "…"
	}
	return fmt.Sprintf("#%d%s [%s] %s %s (%s:%s) → 下次 %s UTC%s · %s%s · prompt=%s",
		row.ID, state, row.Sphere, row.Kind, row.Title, recurrence, row.Cron, next, lastRun, destination, agent, prompt)
}

// errorPreview is the first line of a failure reason, cut to 80 characters.
func errorPreview(reason string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(reason), "\n")
	first = strings.TrimSpace(first)
	if runes := []rune(first); len(runes) > errorListLimit {
		return string(runes[:errorListLimit]) + "…"
	}
	return first
}

// MatchesStatus applies a status filter: active is running and not paused, paused is running and paused, failed is
// running, not paused and last failed, done is finished; any other value matches nothing.
func MatchesStatus(row Schedule, filter string) bool {
	running := row.Status == StatusActive
	switch filter {
	case "active":
		return running && !row.IsPaused()
	case "paused":
		return running && row.IsPaused()
	case "failed":
		return running && !row.IsPaused() && row.LastResult != nil && *row.LastResult == ResultFailed
	case "done":
		return row.Status == StatusDone
	default:
		return false
	}
}
