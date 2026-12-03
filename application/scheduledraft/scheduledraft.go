// Package scheduledraft holds the use case that drafts a schedule from a sentence; it stores nothing.
package scheduledraft

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	scheduling "telebrain/application/schedule"
	"telebrain/domain/schedule"
	"telebrain/domain/scheduledraft"
	settingsdomain "telebrain/domain/settings"

	"pkg/taipei"
)

// DefaultTimeout is how long a draft may take.
const DefaultTimeout = 120 * time.Second

// FailureKind is how a draft failed; the console answers each with its own status.
type FailureKind int

// Failure kinds.
const (
	// BadInput is a request without a usable sentence.
	BadInput FailureKind = iota + 1
	// NotReady is a draft asked for before the settings are saved or while they are not valid.
	NotReady
	// Busy is a draft asked for while another is being made.
	Busy
	// Declined is an answer of the agent that is no schedule, or one the schedule rules refuse.
	Declined
	// Failed is an agent that did not answer.
	Failed
	// TimedOut is an agent that did not answer in time.
	TimedOut
	// Unreadable is the settings or the projects that could not be read.
	Unreadable
)

// Failure is a draft that did not end in a schedule; Message is what the console shows as it is.
type Failure struct {
	Kind    FailureKind
	Message string
	Cause   error
}

// Error implements error.
func (failure *Failure) Error() string {
	if failure.Cause != nil {
		return fmt.Sprintf("%s: %v", failure.Message, failure.Cause)
	}
	return failure.Message
}

// Unwrap returns the cause.
func (failure *Failure) Unwrap() error { return failure.Cause }

func fail(kind FailureKind, message string, cause error) error {
	return &Failure{Kind: kind, Message: message, Cause: cause}
}

// Drafter asks an agent for the answer to a prompt in an isolated session.
type Drafter interface {
	// Draft runs prompt on the agent, with the model when it is not nil, and returns what the agent answered.
	Draft(ctx context.Context, prompt, agent string, model *string) (string, error)
}

// Result is a draft that passed the schedule rules, as it would be stored.
type Result struct {
	Draft schedule.Draft
	// Project is the project the agent named; the draft carries only its id.
	Project *string
}

// DraftSchedule makes a draft of a schedule from a sentence of the operator. One draft is made at a time.
type DraftSchedule struct {
	settings  settingsdomain.Repository
	source    scheduling.SettingsSource
	projects  schedule.ProjectLookup
	drafter   Drafter
	now       func() time.Time
	timeout   time.Duration
	isRunning atomic.Bool
}

// NewDraftSchedule creates the use case; now is time.Now in production.
func NewDraftSchedule(settings settingsdomain.Repository, source scheduling.SettingsSource, projects schedule.ProjectLookup, drafter Drafter, now func() time.Time) *DraftSchedule {
	return &DraftSchedule{settings: settings, source: source, projects: projects, drafter: drafter, now: now, timeout: DefaultTimeout}
}

// WithTimeout sets how long a draft may take and returns the use case.
func (command *DraftSchedule) WithTimeout(timeout time.Duration) *DraftSchedule {
	command.timeout = timeout
	return command
}

// Handle drafts a schedule from the sentence: the brain agent is asked in an isolated session, and its answer must pass
// the rules of a new schedule and name an allowed chat. A failure is a *Failure.
func (command *DraftSchedule) Handle(ctx context.Context, sentence string) (Result, error) {
	sentence = strings.TrimSpace(sentence)
	if sentence == "" {
		return Result{}, fail(BadInput, "sentence 不能是空的", nil)
	}
	if !command.isRunning.CompareAndSwap(false, true) {
		return Result{}, fail(Busy, "已有一個排程正在整理", nil)
	}
	defer command.isRunning.Store(false)

	loaded, err := command.settings.Load(ctx)
	name := loaded.Config.Brain.AssistantName()
	switch {
	case err != nil:
		return Result{}, fail(Unreadable, "讀取設定失敗", err)
	case loaded.State == settingsdomain.LoadStateEmpty:
		return Result{}, fail(NotReady, name+"整理尚未就緒", nil)
	case loaded.State == settingsdomain.LoadStateInvalid:
		return Result{}, fail(NotReady, loaded.Reason, nil)
	}
	config := loaded.Config
	settings, err := command.source.Handle(ctx)
	if err != nil {
		return Result{}, fail(Unreadable, "讀取設定失敗", err)
	}
	names, err := command.projects.Names(ctx)
	if err != nil {
		return Result{}, fail(Unreadable, "讀取專案失敗", err)
	}
	prompt := scheduledraft.BuildPrompt(sentence, command.contextOf(config, settings, names))

	draftCtx, cancel := context.WithTimeout(ctx, command.timeout)
	defer cancel()
	answer, err := command.drafter.Draft(draftCtx, prompt, config.Brain.Agent, config.Brain.Model)
	switch {
	case errors.Is(draftCtx.Err(), context.DeadlineExceeded):
		return Result{}, fail(TimedOut, name+"整理逾時，請再試一次或換個說法", err)
	case err != nil:
		return Result{}, fail(Failed, name+"執行失敗", err)
	}
	proposed, err := scheduledraft.Parse(answer)
	if err != nil {
		return Result{}, declined(config, err.Error())
	}
	return command.validate(ctx, config, settings, proposed)
}

// AssistantName is the display name of the assistant, the default one when the settings cannot be read.
func (command *DraftSchedule) AssistantName(ctx context.Context) string {
	loaded, err := command.settings.Load(ctx)
	if err != nil {
		return settingsdomain.DefaultAssistantName
	}
	return loaded.Config.Brain.AssistantName()
}

func declined(config settingsdomain.Config, reason string) error {
	return fail(Declined, config.Brain.AssistantName()+"沒有整理出可用的排程："+reason, nil)
}

// contextOf describes the installation to the agent; the allowed chats are listed by id.
func (command *DraftSchedule) contextOf(config settingsdomain.Config, settings schedule.Settings, projects []string) scheduledraft.Context {
	ids := make([]int64, 0, len(config.Chat.Allowed))
	for id := range config.Chat.Allowed {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(left, right int) bool { return ids[left] < ids[right] })
	chats := make([]scheduledraft.ChatLabel, 0, len(ids))
	for _, id := range ids {
		label := ""
		if given := config.Chat.Allowed[id].Label; given != nil {
			label = *given
		}
		chats = append(chats, scheduledraft.ChatLabel{ID: strconv.FormatInt(id, 10), Label: label})
	}
	var homeThread *string
	if config.Chat.HomeThreadID != nil {
		text := strconv.FormatInt(*config.Chat.HomeThreadID, 10)
		homeThread = &text
	}
	return scheduledraft.Context{
		LocalNow: taipei.In(command.now()).Format("2006-01-02 15:04"), Timezone: taipei.Name, AllowedChats: chats,
		HomeChatID: strconv.FormatInt(config.Chat.GroupID, 10), HomeThreadID: homeThread,
		Agents: settings.Agents, BrainAgent: config.Brain.Agent, Projects: projects,
	}
}

// validate holds the proposal to the rules of a new schedule: an allowed chat, the topic of the home chat for the home
// chat only, the brain agent for an agent schedule that names none.
func (command *DraftSchedule) validate(ctx context.Context, config settingsdomain.Config, settings schedule.Settings, proposed scheduledraft.Draft) (Result, error) {
	if !settings.AllowsChat(proposed.ChatID) {
		return Result{}, declined(config, schedule.OutsideAllowlist)
	}
	var thread *string
	if proposed.ChatID == strconv.FormatInt(config.Chat.GroupID, 10) && config.Chat.HomeThreadID != nil {
		text := strconv.FormatInt(*config.Chat.HomeThreadID, 10)
		thread = &text
	}
	agentType := proposed.AgentType
	if proposed.Kind == schedule.KindAgent && agentType == nil {
		brain := config.Brain.Agent
		agentType = &brain
	}
	stored, err := schedule.ValidateNew(ctx, schedule.NewInput{
		Title: proposed.Title, Kind: proposed.Kind, Prompt: proposed.Prompt, Cron: proposed.Cron, IsRecurring: proposed.IsRecurring,
		Sphere: proposed.Sphere, ChatID: proposed.ChatID, ThreadID: thread, Project: proposed.Project, AgentType: agentType,
	}, settings, command.projects, command.now())
	var rule *schedule.RuleError
	if errors.As(err, &rule) {
		return Result{}, declined(config, strings.TrimPrefix(rule.Message, "錯誤："))
	}
	if err != nil {
		return Result{}, fail(Failed, config.Brain.AssistantName()+"執行失敗", err)
	}
	return Result{Draft: stored, Project: proposed.Project}, nil
}
