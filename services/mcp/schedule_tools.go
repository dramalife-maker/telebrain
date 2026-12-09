package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	schedulecommand "telebrain/application/schedule/command"
	schedulequery "telebrain/application/schedule/query"
	"telebrain/domain/entityref"
	"telebrain/domain/schedule"
)

// scheduleListLimit is how many schedules schedule_list shows.
const scheduleListLimit = 50

// ThreadResolver finds the topic a chat's only session runs in.
type ThreadResolver interface {
	// SoleThread returns the thread of the chat when exactly one topic has a session there.
	SoleThread(ctx context.Context, chatID string) (string, bool)
}

// ScheduleExecutor runs a schedule at once on behalf of schedule_execute.
type ScheduleExecutor interface {
	// ExecuteNow runs the active schedule without changing its lifecycle and answers with the text the brain reads.
	ExecuteNow(ctx context.Context, id int64) string
}

// ScheduleTools are the schedule_* tools. Every method answers with the text the brain reads, errors included.
type ScheduleTools struct {
	create   *schedulecommand.CreateSchedule
	edit     *schedulecommand.EditSchedule
	cancel   *schedulecommand.CancelSchedule
	pause    *schedulecommand.PauseSchedule
	resume   *schedulecommand.ResumeSchedule
	list     *schedulequery.ListForTool
	get      *schedulequery.GetSchedule
	threads  ThreadResolver
	executor ScheduleExecutor
}

// NewScheduleTools creates the tools; threads and executor may be nil.
func NewScheduleTools(
	create *schedulecommand.CreateSchedule,
	edit *schedulecommand.EditSchedule,
	cancel *schedulecommand.CancelSchedule,
	pause *schedulecommand.PauseSchedule,
	resume *schedulecommand.ResumeSchedule,
	list *schedulequery.ListForTool,
	get *schedulequery.GetSchedule,
	threads ThreadResolver,
	executor ScheduleExecutor,
) *ScheduleTools {
	return &ScheduleTools{create: create, edit: edit, cancel: cancel, pause: pause, resume: resume, list: list, get: get, threads: threads, executor: executor}
}

// ScheduleAddArguments are the arguments of schedule_add.
type ScheduleAddArguments struct {
	Title       string      `json:"title"`
	Kind        string      `json:"kind"`
	Prompt      string      `json:"prompt"`
	Cron        string      `json:"cron"`
	IsRecurring bool        `json:"is_recurring"`
	Sphere      string      `json:"sphere"`
	ChatID      FlexibleID  `json:"chat_id"`
	AgentType   *string     `json:"agent_type"`
	AgentModel  *string     `json:"agent_model"`
	ThreadID    *FlexibleID `json:"message_thread_id"`
}

// ScheduleIDArguments are the arguments of the tools that name one schedule.
type ScheduleIDArguments struct {
	ScheduleID int64 `json:"schedule_id"`
}

// ScheduleEditArguments are the arguments of schedule_edit; a nil field was omitted.
type ScheduleEditArguments struct {
	ScheduleID  int64       `json:"schedule_id"`
	Title       *string     `json:"title"`
	Kind        *string     `json:"kind"`
	Prompt      *string     `json:"prompt"`
	Cron        *string     `json:"cron"`
	IsRecurring *bool       `json:"is_recurring"`
	Sphere      *string     `json:"sphere"`
	ChatID      *FlexibleID `json:"chat_id"`
	AgentType   *string     `json:"agent_type"`
	AgentModel  *string     `json:"agent_model"`
	ThreadID    *FlexibleID `json:"message_thread_id"`
}

func identifierText(identifier *FlexibleID) *string {
	if identifier == nil {
		return nil
	}
	text := string(*identifier)
	return &text
}

// Add creates a schedule. A thread the caller left out is filled with the only topic of the chat that has a
// session; a thread the caller named is kept.
func (tools *ScheduleTools) Add(ctx context.Context, arguments ScheduleAddArguments) string {
	input := schedule.NewInput{
		Title: arguments.Title, Kind: arguments.Kind, Prompt: arguments.Prompt, Cron: arguments.Cron, IsRecurring: arguments.IsRecurring,
		Sphere: arguments.Sphere, ChatID: string(arguments.ChatID), ThreadID: identifierText(arguments.ThreadID),
		AgentType: arguments.AgentType, AgentModel: arguments.AgentModel,
	}
	if input.ThreadID == nil && tools.threads != nil {
		if thread, found := tools.threads.SoleThread(ctx, strings.TrimSpace(input.ChatID)); found {
			input.ThreadID = &thread
		}
	}
	id, err := tools.create.Handle(ctx, input)
	if err != nil {
		return failureText(err)
	}
	row, err := tools.get.Handle(ctx, id)
	if err != nil {
		return fmt.Sprintf("已建立排程 %s。", entityref.Format(entityref.Schedule, id))
	}
	return fmt.Sprintf("已建立排程 %s。\n%s", entityref.Format(entityref.Schedule, id), schedule.Line(row, false))
}

// List shows up to 50 schedules, one line each with the prompt cut to 60 characters.
func (tools *ScheduleTools) List(ctx context.Context) string {
	rows, err := tools.list.Handle(ctx, scheduleListLimit)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if len(rows) == 0 {
		return "目前沒有排程。"
	}
	lines := make([]string, len(rows))
	for index, row := range rows {
		lines[index] = schedule.Line(row, true)
	}
	return strings.Join(lines, "\n")
}

// Get shows one schedule with its whole prompt.
func (tools *ScheduleTools) Get(ctx context.Context, arguments ScheduleIDArguments) string {
	row, err := tools.get.Handle(ctx, arguments.ScheduleID)
	if err != nil {
		return failureText(err)
	}
	return schedule.Line(row, false)
}

// Edit changes the given fields of an active schedule.
func (tools *ScheduleTools) Edit(ctx context.Context, arguments ScheduleEditArguments) string {
	updated, err := tools.edit.Handle(ctx, schedulecommand.EditInput{
		ID: arguments.ScheduleID, Title: arguments.Title, Kind: arguments.Kind, Prompt: arguments.Prompt, Cron: arguments.Cron,
		IsRecurring: arguments.IsRecurring, Sphere: arguments.Sphere, ChatID: identifierText(arguments.ChatID), ThreadID: identifierText(arguments.ThreadID),
		AgentType: arguments.AgentType, AgentModel: arguments.AgentModel,
	})
	if err != nil {
		if errors.Is(err, schedule.ErrNothingToChange) {
			return "沒有帶任何要改的欄位。"
		}
		return failureText(err)
	}
	return fmt.Sprintf("排程 %s 已更新。\n%s", entityref.Format(entityref.Schedule, arguments.ScheduleID), schedule.Line(updated, false))
}

// Remove cancels a schedule: it is marked done and no longer fires.
func (tools *ScheduleTools) Remove(ctx context.Context, arguments ScheduleIDArguments) string {
	cancelled, err := tools.cancel.Handle(ctx, arguments.ScheduleID)
	switch {
	case err != nil:
		return "錯誤：" + err.Error()
	case !cancelled:
		return fmt.Sprintf("錯誤：找不到可取消的排程 %s。", entityref.Format(entityref.Schedule, arguments.ScheduleID))
	}
	return fmt.Sprintf("排程 %s 已取消。", entityref.Format(entityref.Schedule, arguments.ScheduleID))
}

// Pause holds an active schedule.
func (tools *ScheduleTools) Pause(ctx context.Context, arguments ScheduleIDArguments) string {
	id := arguments.ScheduleID
	result, err := tools.pause.Handle(ctx, id)
	switch {
	case err != nil:
		return "錯誤：" + err.Error()
	case result == schedule.Paused:
		return fmt.Sprintf("排程 %s 已暫停。", entityref.Format(entityref.Schedule, id))
	case result == schedule.AlreadyPaused:
		return fmt.Sprintf("排程 %s 本來就是暫停中。", entityref.Format(entityref.Schedule, id))
	case result == schedule.PauseOfFinished:
		return fmt.Sprintf("錯誤：排程 %s 已結束，無法暫停。", entityref.Format(entityref.Schedule, id))
	default:
		return fmt.Sprintf("錯誤：找不到排程 %s。", entityref.Format(entityref.Schedule, id))
	}
}

// Resume releases a paused schedule, counting its next run from now.
func (tools *ScheduleTools) Resume(ctx context.Context, arguments ScheduleIDArguments) string {
	id := arguments.ScheduleID
	result, err := tools.resume.Handle(ctx, id)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	switch result.Kind {
	case schedule.Resumed:
		return fmt.Sprintf("排程 %s 已恢復，下次 %s UTC。", entityref.Format(entityref.Schedule, id), schedule.UTCText(*result.Next))
	case schedule.NotPaused:
		return fmt.Sprintf("排程 %s 沒有暫停。", entityref.Format(entityref.Schedule, id))
	case schedule.ResumeExpired:
		return "錯誤：" + schedule.ExpiredMessage + "。"
	case schedule.ResumeBadRule:
		return "錯誤：" + result.Message
	case schedule.ResumeOfFinished:
		return fmt.Sprintf("錯誤：排程 %s 已結束，無法恢復。", entityref.Format(entityref.Schedule, id))
	default:
		return fmt.Sprintf("錯誤：找不到排程 %s。", entityref.Format(entityref.Schedule, id))
	}
}

// Execute runs an active schedule now without moving its next run.
func (tools *ScheduleTools) Execute(ctx context.Context, arguments ScheduleIDArguments) string {
	if tools.executor == nil {
		return "錯誤：排程執行器未就緒。"
	}
	return tools.executor.ExecuteNow(ctx, arguments.ScheduleID)
}

// errorPrefix starts the text of a failed tool call.
const errorPrefix = "錯誤："

// failureText is the text of a failed call: a rejected input already carries its 「錯誤：」, the rest get it.
func failureText(err error) string {
	var (
		ruleErr     *schedule.RuleError
		notFoundErr *schedule.NotFoundError
		finishedErr *schedule.FinishedError
	)
	switch {
	case errors.As(err, &ruleErr):
		if strings.HasPrefix(ruleErr.Message, errorPrefix) {
			return ruleErr.Message
		}
		return errorPrefix + ruleErr.Message
	case errors.As(err, &notFoundErr):
		return fmt.Sprintf("錯誤：找不到排程 %s。", entityref.Format(entityref.Schedule, notFoundErr.ID))
	case errors.As(err, &finishedErr):
		return fmt.Sprintf("錯誤：排程 %s 已經是 %s，不能編輯。", entityref.Format(entityref.Schedule, finishedErr.ID), finishedErr.Status)
	default:
		return "錯誤：" + err.Error()
	}
}
