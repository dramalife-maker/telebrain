// Package command holds the schedule write use cases; each publishes the schedules topic after its write succeeds.
package command

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	scheduling "telebrain/application/schedule"
	"telebrain/domain/event"
	"telebrain/domain/schedule"
)

func notFound(id int64) error { return &schedule.NotFoundError{ID: id} }

// rejected is an error whose text the user sees as it is.
func rejected(message string) error { return &schedule.RuleError{Message: message} }

// CreateSchedule stores a new schedule.
type CreateSchedule struct {
	repository schedule.Repository
	settings   scheduling.SettingsSource
	projects   schedule.ProjectLookup
	publisher  event.Publisher
	now        func() time.Time
}

// NewCreateSchedule creates the command; now is time.Now in production.
func NewCreateSchedule(repository schedule.Repository, settings scheduling.SettingsSource, projects schedule.ProjectLookup, publisher event.Publisher, now func() time.Time) *CreateSchedule {
	return &CreateSchedule{repository: repository, settings: settings, projects: projects, publisher: publisher, now: now}
}

// Handle validates the input as the Rust implementation does and stores it. With enforceAllowlist the chat must be
// one of the allowed chats of the settings, as the console requires; the brain's tool does not. Settings that are
// not usable are scheduling.ErrSetupIncomplete or an *scheduling.InvalidSettingsError and a rejected input a
// *schedule.RuleError.
func (command *CreateSchedule) Handle(ctx context.Context, input schedule.NewInput, enforceAllowlist bool) (int64, error) {
	settings, err := command.settings.Handle(ctx)
	if err != nil {
		return 0, err
	}
	if enforceAllowlist && !chatIsAllowed(settings, input.ChatID) {
		return 0, rejected(outsideAllowlist)
	}
	draft, err := schedule.ValidateNew(ctx, input, settings, command.projects, command.now())
	if err != nil {
		return 0, err
	}
	id, err := command.repository.Add(ctx, draft, command.now())
	if err != nil {
		return 0, fmt.Errorf("create schedule: %w", err)
	}
	command.publisher.Publish(event.TopicSchedules)
	return id, nil
}

// outsideAllowlist is the text of a target chat that the settings do not allow.
const outsideAllowlist = "chat_id 不在允許清單內"

// guardTarget refuses an update that moves the schedule to a target whose chat is not allowed. An update that leaves
// the chat and the thread as they are is never refused.
func guardTarget(settings schedule.Settings, row schedule.Schedule, update schedule.Update) error {
	chatID, thread := row.ChatID, row.ThreadID
	if update.ChatID != nil {
		chatID = *update.ChatID
	}
	if update.ThreadID.Set {
		thread = update.ThreadID.Value
	}
	if chatID == row.ChatID && sameThread(thread, row.ThreadID) {
		return nil
	}
	if !chatIsAllowed(settings, strconv.FormatInt(chatID, 10)) {
		return rejected(outsideAllowlist)
	}
	return nil
}

func sameThread(left, right *int64) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func chatIsAllowed(settings schedule.Settings, chatID string) bool {
	for _, allowed := range settings.AllowedChats {
		if strconv.FormatInt(allowed, 10) == chatID {
			return true
		}
	}
	return false
}

// EditInput is the brain's schedule_edit: only the fields that are set change; an empty project, agent model or
// thread clears it.
type EditInput struct {
	ID          int64
	Title       *string
	Kind        *string
	Prompt      *string
	Cron        *string
	IsRecurring *bool
	Sphere      *string
	ChatID      *string
	ThreadID    *string
	Project     *string
	AgentType   *string
	AgentModel  *string
}

// EditSchedule changes fields of an active schedule as the brain's tool does.
type EditSchedule struct {
	repository schedule.Repository
	settings   scheduling.SettingsSource
	projects   schedule.ProjectLookup
	publisher  event.Publisher
	now        func() time.Time
}

// NewEditSchedule creates the command.
func NewEditSchedule(repository schedule.Repository, settings scheduling.SettingsSource, projects schedule.ProjectLookup, publisher event.Publisher, now func() time.Time) *EditSchedule {
	return &EditSchedule{repository: repository, settings: settings, projects: projects, publisher: publisher, now: now}
}

// Handle applies the edit and returns the schedule as stored; failures are *schedule.NotFoundError,
// *schedule.FinishedError, a *schedule.RuleError and schedule.ErrNothingToChange.
func (command *EditSchedule) Handle(ctx context.Context, input EditInput) (schedule.Schedule, error) {
	row, err := command.repository.Get(ctx, input.ID)
	if err != nil {
		return schedule.Schedule{}, fmt.Errorf("read schedule: %w", err)
	}
	if row == nil {
		return schedule.Schedule{}, notFound(input.ID)
	}
	if row.Status != schedule.StatusActive {
		return schedule.Schedule{}, &schedule.FinishedError{ID: input.ID, Status: row.Status}
	}
	settings, err := command.settings.Handle(ctx)
	if err != nil {
		return schedule.Schedule{}, err
	}
	update, err := command.build(ctx, input, *row, settings)
	if err != nil {
		return schedule.Schedule{}, err
	}
	if err := guardTarget(settings, *row, update); err != nil {
		return schedule.Schedule{}, err
	}
	changed, err := command.repository.Update(ctx, input.ID, update)
	if err != nil {
		return schedule.Schedule{}, fmt.Errorf("edit schedule: %w", err)
	}
	if !changed {
		return schedule.Schedule{}, schedule.ErrNothingToChange
	}
	command.publisher.Publish(event.TopicSchedules)
	updated, err := command.repository.Get(ctx, input.ID)
	if err != nil || updated == nil {
		return schedule.Schedule{}, errors.Join(err, notFound(input.ID))
	}
	return *updated, nil
}

func (command *EditSchedule) build(ctx context.Context, input EditInput, row schedule.Schedule, settings schedule.Settings) (schedule.Update, error) {
	var update schedule.Update
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return update, rejected("錯誤：title 不能是空的。")
		}
		update.Title = &title
	}
	if input.Prompt != nil {
		prompt := strings.TrimSpace(*input.Prompt)
		if prompt == "" {
			return update, rejected("錯誤：prompt 不能是空的。")
		}
		update.Prompt = &prompt
	}
	if input.Sphere != nil {
		if !contains(schedule.Spheres, *input.Sphere) {
			return update, rejected(fmt.Sprintf("錯誤：sphere 只能是 %s。", schedule.DebugList(schedule.Spheres)))
		}
		update.Sphere = input.Sphere
	}
	if input.ChatID != nil {
		chat := strings.TrimSpace(*input.ChatID)
		if chat == "" {
			return update, rejected("錯誤：chat_id 不能是空的。")
		}
		chatID, err := strconv.ParseInt(chat, 10, 64)
		if err != nil {
			return update, rejected("錯誤：chat_id 必須是整數。")
		}
		update.ChatID = &chatID
	}
	if input.ThreadID != nil {
		thread, err := parseThread(input.ThreadID)
		if err != nil {
			return update, rejected("錯誤：message_thread_id 必須是整數。")
		}
		update.ThreadID = schedule.Optional[int64]{Set: true, Value: thread}
	}
	kind := row.Kind
	if input.Kind != nil {
		kind = *input.Kind
	}
	if !contains(schedule.Kinds, kind) {
		return update, rejected(fmt.Sprintf("錯誤：kind 只能是 %s。", schedule.DebugList(schedule.Kinds)))
	}
	if kind == schedule.KindStatic {
		err := command.buildStatic(input, &update)
		if err != nil {
			return update, err
		}
	} else if err := command.buildAgent(ctx, input, row, settings, &update); err != nil {
		return update, err
	}
	if input.Cron != nil || input.IsRecurring != nil {
		cron, isRecurring := row.Cron, row.IsRecurring
		if input.Cron != nil {
			cron = *input.Cron
		}
		if input.IsRecurring != nil {
			isRecurring = *input.IsRecurring
		}
		valid, next, err := schedule.ValidateRule(cron, isRecurring, settings.Timezone, command.now())
		if err != nil {
			return update, err
		}
		update.Cron, update.IsRecurring, update.NextRun = &valid, &isRecurring, &next
	}
	return update, nil
}

func (command *EditSchedule) buildStatic(input EditInput, update *schedule.Update) error {
	if nonEmpty(input.AgentType) || nonEmpty(input.AgentModel) || nonEmpty(input.Project) {
		return rejected("錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。")
	}
	if input.Kind != nil {
		update.Kind = input.Kind
		update.AgentType, update.AgentModel, update.ProjectID = schedule.Clear[string](), schedule.Clear[string](), schedule.Clear[int64]()
	}
	return nil
}

func (command *EditSchedule) buildAgent(ctx context.Context, input EditInput, row schedule.Schedule, settings schedule.Settings, update *schedule.Update) error {
	effective := row.AgentType
	if input.AgentType != nil {
		effective = input.AgentType
	}
	if effective == nil || *effective == "" {
		return rejected("錯誤：kind=agent 時必須指定 agent_type。")
	}
	if input.AgentType != nil {
		if !contains(settings.Agents, *input.AgentType) {
			return rejected(fmt.Sprintf("錯誤：沒有 %q 這個 agent。可用的是：%s", *input.AgentType, schedule.DebugList(settings.Agents)))
		}
		update.AgentType = schedule.Some(*input.AgentType)
	}
	if input.AgentModel != nil {
		update.AgentModel = schedule.Clear[string]()
		if *input.AgentModel != "" {
			update.AgentModel = schedule.Some(*input.AgentModel)
		}
	}
	if input.Project != nil {
		update.ProjectID = schedule.Clear[int64]()
		if *input.Project != "" {
			id, err := schedule.ResolveProject(ctx, command.projects, *input.Project)
			if err != nil {
				return err
			}
			update.ProjectID = schedule.Some(id)
		}
	}
	if input.Kind != nil {
		update.Kind = input.Kind
	}
	return nil
}

func nonEmpty(text *string) bool { return text != nil && *text != "" }

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// parseThread reads a thread identifier; blank text is no thread.
func parseThread(text *string) (*int64, error) {
	if text == nil || strings.TrimSpace(*text) == "" {
		return nil, nil
	}
	value, err := strconv.ParseInt(strings.TrimSpace(*text), 10, 64)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

// ReplaceInput is the console's edit of a schedule: the title, prompt, sphere, chat and thread are always
// replaced, the rule when both parts are given, and the agent part decides the kind: present is an agent
// schedule, absent a static one.
type ReplaceInput struct {
	ID          int64
	Title       string
	Prompt      string
	Sphere      string
	ChatID      string
	ThreadID    *string
	Agent       *ReplaceAgent
	Cron        *string
	IsRecurring *bool
}

// ReplaceAgent is the agent part of ReplaceInput.
type ReplaceAgent struct {
	AgentType  string
	AgentModel *string
	ProjectID  *int64
}

// ReplaceSchedule rewrites an active schedule as the console does.
type ReplaceSchedule struct {
	repository schedule.Repository
	settings   scheduling.SettingsSource
	projects   schedule.ProjectLookup
	publisher  event.Publisher
	now        func() time.Time
}

// NewReplaceSchedule creates the command.
func NewReplaceSchedule(repository schedule.Repository, settings scheduling.SettingsSource, projects schedule.ProjectLookup, publisher event.Publisher, now func() time.Time) *ReplaceSchedule {
	return &ReplaceSchedule{repository: repository, settings: settings, projects: projects, publisher: publisher, now: now}
}

// Handle applies the replacement; failures are a *schedule.RuleError, *schedule.NotFoundError,
// *schedule.FinishedError and schedule.ErrNothingToChange.
func (command *ReplaceSchedule) Handle(ctx context.Context, input ReplaceInput) error {
	title, prompt, chat := strings.TrimSpace(input.Title), strings.TrimSpace(input.Prompt), strings.TrimSpace(input.ChatID)
	switch {
	case title == "":
		return rejected("標題不可為空")
	case prompt == "":
		return rejected("prompt 不可為空")
	case !contains(schedule.Spheres, input.Sphere):
		return rejected(fmt.Sprintf("sphere 只能是 %s", schedule.DebugList(schedule.Spheres)))
	case chat == "":
		return rejected("chat_id 不可為空")
	}
	chatID, err := strconv.ParseInt(chat, 10, 64)
	if err != nil {
		return rejected("chat_id 必須是整數")
	}
	thread, err := parseThread(input.ThreadID)
	if err != nil {
		return rejected("message_thread_id 必須是整數")
	}
	row, err := command.repository.Get(ctx, input.ID)
	if err != nil {
		return fmt.Errorf("read schedule: %w", err)
	}
	if row == nil {
		return notFound(input.ID)
	}
	if row.Status != schedule.StatusActive {
		return &schedule.FinishedError{ID: input.ID, Status: row.Status}
	}
	settings, err := command.settings.Handle(ctx)
	if err != nil {
		return err
	}
	update := schedule.Update{Title: &title, Prompt: &prompt, Sphere: &input.Sphere, ChatID: &chatID, ThreadID: schedule.Optional[int64]{Set: true, Value: thread}}
	if (input.Cron == nil) != (input.IsRecurring == nil) {
		return rejected("請同時提供 cron 與 is_recurring")
	}
	if input.Cron != nil {
		cron, next, ruleErr := schedule.ValidateRule(*input.Cron, *input.IsRecurring, settings.Timezone, command.now())
		if ruleErr != nil {
			return ruleErr
		}
		update.Cron, update.IsRecurring, update.NextRun = &cron, input.IsRecurring, &next
	}
	if err := command.replaceAgent(ctx, input.Agent, settings, &update); err != nil {
		return err
	}
	if err := guardTarget(settings, *row, update); err != nil {
		return err
	}
	changed, err := command.repository.Update(ctx, input.ID, update)
	if err != nil {
		return fmt.Errorf("replace schedule: %w", err)
	}
	if !changed {
		return schedule.ErrNothingToChange
	}
	command.publisher.Publish(event.TopicSchedules)
	return nil
}

func (command *ReplaceSchedule) replaceAgent(ctx context.Context, agent *ReplaceAgent, settings schedule.Settings, update *schedule.Update) error {
	if agent == nil {
		static := schedule.KindStatic
		update.Kind = &static
		update.AgentType, update.AgentModel, update.ProjectID = schedule.Clear[string](), schedule.Clear[string](), schedule.Clear[int64]()
		return nil
	}
	agentType := strings.TrimSpace(agent.AgentType)
	if agentType == "" {
		return rejected("agent_type 不可為空")
	}
	if !contains(settings.ConfiguredAgents, agentType) {
		return rejected(fmt.Sprintf("沒有 %q 這個 agent", agentType))
	}
	if agent.ProjectID != nil {
		exists, err := command.projects.Exists(ctx, *agent.ProjectID)
		if err != nil {
			return fmt.Errorf("verify project: %w", err)
		}
		if !exists {
			return rejected("找不到專案")
		}
	}
	kind := schedule.KindAgent
	update.Kind = &kind
	update.AgentType = schedule.Some(agentType)
	update.AgentModel = schedule.Clear[string]()
	if agent.AgentModel != nil && strings.TrimSpace(*agent.AgentModel) != "" {
		update.AgentModel = schedule.Some(strings.TrimSpace(*agent.AgentModel))
	}
	update.ProjectID = schedule.Optional[int64]{Set: true, Value: agent.ProjectID}
	return nil
}

// CancelSchedule marks an active schedule done.
type CancelSchedule struct {
	repository schedule.Repository
	publisher  event.Publisher
}

// NewCancelSchedule creates the command.
func NewCancelSchedule(repository schedule.Repository, publisher event.Publisher) *CancelSchedule {
	return &CancelSchedule{repository: repository, publisher: publisher}
}

// Handle cancels the schedule and reports whether an active schedule was found.
func (command *CancelSchedule) Handle(ctx context.Context, id int64) (bool, error) {
	cancelled, err := command.repository.Cancel(ctx, id)
	if err != nil {
		return false, fmt.Errorf("cancel schedule: %w", err)
	}
	if cancelled {
		command.publisher.Publish(event.TopicSchedules)
	}
	return cancelled, nil
}

// DeleteSchedule removes a schedule of any status.
type DeleteSchedule struct {
	repository schedule.Repository
	publisher  event.Publisher
}

// NewDeleteSchedule creates the command.
func NewDeleteSchedule(repository schedule.Repository, publisher event.Publisher) *DeleteSchedule {
	return &DeleteSchedule{repository: repository, publisher: publisher}
}

// Handle deletes the schedule and reports whether it existed.
func (command *DeleteSchedule) Handle(ctx context.Context, id int64) (bool, error) {
	deleted, err := command.repository.Delete(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete schedule: %w", err)
	}
	if deleted {
		command.publisher.Publish(event.TopicSchedules)
	}
	return deleted, nil
}

// PauseSchedule holds an active schedule.
type PauseSchedule struct {
	repository schedule.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewPauseSchedule creates the command.
func NewPauseSchedule(repository schedule.Repository, publisher event.Publisher, now func() time.Time) *PauseSchedule {
	return &PauseSchedule{repository: repository, publisher: publisher, now: now}
}

// Handle pauses the schedule; its next run is kept. A change between the read and the write is reported as the
// state the schedule is in then.
func (command *PauseSchedule) Handle(ctx context.Context, id int64) (schedule.PauseResult, error) {
	row, err := command.repository.Get(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("read schedule: %w", err)
	}
	if result, isFinal := pauseState(row); isFinal {
		return result, nil
	}
	paused, err := command.repository.Pause(ctx, id, command.now())
	if err != nil {
		return 0, fmt.Errorf("pause schedule: %w", err)
	}
	if paused {
		command.publisher.Publish(event.TopicSchedules)
		return schedule.Paused, nil
	}
	row, err = command.repository.Get(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("read schedule: %w", err)
	}
	if result, isFinal := pauseState(row); isFinal {
		return result, nil
	}
	return 0, errors.New("the schedule could not be paused")
}

// pauseState decides from a row whether pausing is already settled.
func pauseState(row *schedule.Schedule) (schedule.PauseResult, bool) {
	switch {
	case row == nil:
		return schedule.PauseOfMissing, true
	case row.Status != schedule.StatusActive:
		return schedule.PauseOfFinished, true
	case row.IsPaused():
		return schedule.AlreadyPaused, true
	default:
		return 0, false
	}
}

// ResumeSchedule releases a paused schedule.
type ResumeSchedule struct {
	repository schedule.Repository
	settings   scheduling.SettingsSource
	publisher  event.Publisher
	now        func() time.Time
}

// NewResumeSchedule creates the command.
func NewResumeSchedule(repository schedule.Repository, settings scheduling.SettingsSource, publisher event.Publisher, now func() time.Time) *ResumeSchedule {
	return &ResumeSchedule{repository: repository, settings: settings, publisher: publisher, now: now}
}

// Handle resumes the schedule: the next run is computed from now, the time missed while paused is not made up, and
// a one-time schedule whose time has passed cannot be resumed.
func (command *ResumeSchedule) Handle(ctx context.Context, id int64) (schedule.ResumeResult, error) {
	row, err := command.repository.Get(ctx, id)
	if err != nil {
		return schedule.ResumeResult{}, fmt.Errorf("read schedule: %w", err)
	}
	if result, isFinal := resumeState(row); isFinal {
		return result, nil
	}
	settings, err := command.settings.Handle(ctx)
	if err != nil {
		return schedule.ResumeResult{}, err
	}
	next, isFuture, err := schedule.NextAfter(row.IsRecurring, row.Cron, settings.Timezone, command.now())
	var bad schedule.BadSchedule
	switch {
	case errors.As(err, &bad):
		return schedule.ResumeResult{Kind: schedule.ResumeBadRule, Message: bad.Error()}, nil
	case err != nil:
		return schedule.ResumeResult{}, err
	case !isFuture:
		return schedule.ResumeResult{Kind: schedule.ResumeExpired}, nil
	}
	resumed, err := command.repository.Resume(ctx, id, next)
	if err != nil {
		return schedule.ResumeResult{}, fmt.Errorf("resume schedule: %w", err)
	}
	if resumed {
		command.publisher.Publish(event.TopicSchedules)
		return schedule.ResumeResult{Kind: schedule.Resumed, Next: &next}, nil
	}
	row, err = command.repository.Get(ctx, id)
	if err != nil {
		return schedule.ResumeResult{}, fmt.Errorf("read schedule: %w", err)
	}
	if result, isFinal := resumeState(row); isFinal {
		return result, nil
	}
	return schedule.ResumeResult{}, errors.New("the schedule could not be resumed")
}

// resumeState decides from a row whether resuming is already settled.
func resumeState(row *schedule.Schedule) (schedule.ResumeResult, bool) {
	switch {
	case row == nil:
		return schedule.ResumeResult{Kind: schedule.ResumeOfMissing}, true
	case row.Status != schedule.StatusActive:
		return schedule.ResumeResult{Kind: schedule.ResumeOfFinished}, true
	case !row.IsPaused():
		return schedule.ResumeResult{Kind: schedule.NotPaused, Next: row.NextRun}, true
	default:
		return schedule.ResumeResult{}, false
	}
}

// ClaimSchedule lets one scheduler take a due schedule.
type ClaimSchedule struct {
	repository schedule.Repository
	publisher  event.Publisher
}

// NewClaimSchedule creates the command.
func NewClaimSchedule(repository schedule.Repository, publisher event.Publisher) *ClaimSchedule {
	return &ClaimSchedule{repository: repository, publisher: publisher}
}

// Handle moves the schedule on while it is still due at expectedNext and reports whether this caller got it.
func (command *ClaimSchedule) Handle(ctx context.Context, id int64, expectedNext time.Time, advance schedule.Advance) (bool, error) {
	claimed, err := command.repository.Claim(ctx, id, expectedNext, advance)
	if err != nil {
		return false, fmt.Errorf("claim schedule: %w", err)
	}
	if claimed {
		command.publisher.Publish(event.TopicSchedules)
	}
	return claimed, nil
}

// RecordScheduleRun stores the outcome of a run.
type RecordScheduleRun struct {
	repository schedule.Repository
	publisher  event.Publisher
}

// NewRecordScheduleRun creates the command.
func NewRecordScheduleRun(repository schedule.Repository, publisher event.Publisher) *RecordScheduleRun {
	return &RecordScheduleRun{repository: repository, publisher: publisher}
}

// Handle records the result (ok, failed or skipped) and, for a failure, its reason.
func (command *RecordScheduleRun) Handle(ctx context.Context, id int64, at time.Time, result string, detail *string) error {
	if err := command.repository.RecordRun(ctx, id, at, result, detail); err != nil {
		return fmt.Errorf("record schedule run: %w", err)
	}
	command.publisher.Publish(event.TopicSchedules)
	return nil
}
