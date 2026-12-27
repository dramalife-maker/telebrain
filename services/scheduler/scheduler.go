// Package scheduler fires the due schedules: a static schedule sends its text, an agent schedule runs a throwaway
// agent session and delivers what the agent queued with send_message.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/entityref"
	"telebrain/domain/hometopic"
	"telebrain/domain/relay"
	"telebrain/domain/schedule"
	"telebrain/services/brain"
)

// errNoRunCredentials is why no agent runs when the scheduler has no way to issue the credential of a run.
const errNoRunCredentials = "未設定短命 agent 的執行憑證"

// lastErrorLimit is how many characters of a failure reason are stored.
const lastErrorLimit = 500

// DueReader lists the schedules that are due.
type DueReader interface {
	Handle(ctx context.Context, now time.Time) ([]schedule.Schedule, error)
}

// ScheduleReader reads one schedule.
type ScheduleReader interface {
	Handle(ctx context.Context, id int64) (schedule.Schedule, error)
}

// Claimer lets one scheduler take a due schedule.
type Claimer interface {
	Handle(ctx context.Context, id int64, expectedNext time.Time, advance schedule.Advance) (bool, error)
}

// RunRecorder stores the outcome of a run.
type RunRecorder interface {
	Handle(ctx context.Context, id int64, at time.Time, result string, detail *string) error
}

// AuditWriter appends a line to the audit log.
type AuditWriter interface {
	Handle(ctx context.Context, content string) error
}

// AuditTrimmer bounds the audit log.
type AuditTrimmer interface {
	Handle(ctx context.Context) (int64, error)
}

// RunTokens issues the credentials of short-lived agent runs; *mcp.RunRegistry implements it.
type RunTokens interface {
	// BeginScheduled issues the token of a scheduled agent run; end revokes it.
	BeginScheduled() (token string, end func())
	// BeginFollowup issues the token of the run of a followup; end revokes it.
	BeginFollowup(id int64) (token string, end func())
	// TakeFollowupResult returns the result the followup_complete of the run of followup id accepted, and forgets it.
	// The followup itself may be deleted by then.
	TakeFollowupResult(id int64) (summary string, isCompleted bool)
}

// ReplySource hands out the reply an agent queued with send_message.
type ReplySource interface {
	Pop(chatID string, threadID *string) (relay.Reply, bool)
}

// Dependencies are the collaborators of a Scheduler.
type Dependencies struct {
	Due      DueReader
	Get      ScheduleReader
	Claim    Claimer
	Record   RunRecorder
	Audit    AuditWriter
	Trim     AuditTrimmer
	Resolver domain.Resolver
	Replies  ReplySource
	// Runs issues the credential a short-lived agent session connects to the MCP server with; without it no agent runs.
	Runs RunTokens
	// Followups are the use cases the due followups run on; without them no followup runs.
	Followups FollowupDependencies
	// Activity, when set, is told of the agent runs in progress.
	Activity *Activity
	// Threads, when set, resolves the topic each run is delivered to; without it a row keeps its own.
	Threads schedule.ThreadResolver
}

// Options are what a running scheduler is configured with.
type Options struct {
	PollInterval time.Duration
	MaxLateness  time.Duration
	Messenger    chat.Messenger
	// Files sends the files an agent schedule replies with; without it every such file is reported as not sent.
	Files chat.FileSender
	// Home is the folder the run of an agent works in; a run whose agent has none that can be used fails.
	Home func(agentName string) (string, error)
	// AccessNote tells a run what its agent may use in home; nil tells nothing.
	AccessNote func(ctx context.Context, agentName, home string) string
	// Rules are the rules of an agent in its home.
	Rules func(agentName, home string) RunRules
	// MCPServer is the server the agent sessions call; each run connects with the token of its own run, and the tools the
	// server offers it are the ones of its gate: AllowedTitles for a schedule, FollowupTitles for a followup.
	MCPServer      domain.MCPServer
	AllowedTitles  []string
	FollowupTitles []string
	// Refuses reports whether nothing may be sent to the chat: a coworker group. Its schedules and followups are not run.
	Refuses func(chatID int64) bool
	// Now is time.Now in production.
	Now func() time.Time
}

// Scheduler fires schedules.
type Scheduler struct {
	deps    Dependencies
	options Options
	// titles and followupTitles are the tools the gate of a schedule and of a followup allows by name.
	titles, followupTitles titleSet
}

// reservedTitles are the followup titles a schedule is not given.
func (scheduler *Scheduler) reservedTitles() titleSet {
	return reservedFor(scheduler.titles, scheduler.followupTitles)
}

// reservedFor are the titles of followup that allowed does not hold.
func reservedFor(allowed, followup titleSet) titleSet {
	reserved := titleSet{}
	for title := range followup {
		if _, isShared := allowed[title]; !isShared {
			reserved[title] = struct{}{}
		}
	}
	return reserved
}

// New creates a scheduler.
func New(deps Dependencies, options Options) *Scheduler {
	if options.Now == nil {
		options.Now = time.Now
	}
	if deps.Activity == nil {
		deps.Activity = NewActivity()
	}
	return &Scheduler{deps: deps, options: options, titles: newTitleSet(options.AllowedTitles), followupTitles: newTitleSet(options.FollowupTitles)}
}

// workplace is what the session of a run is opened with and told: the home of its agent, the gate of the run, and what
// the agent may use as a paragraph that ends with a blank line, or nothing.
type workplace struct {
	home, note string
	gate       domain.PermissionGate
}

func (scheduler *Scheduler) workplace(ctx context.Context, agentName string, allowed, reserved titleSet) (workplace, error) {
	home, err := scheduler.options.Home(agentName)
	if err != nil {
		return workplace{}, err
	}
	result := workplace{home: home, gate: &gate{allowed: allowed, reserved: reserved, attached: []string{scheduler.options.MCPServer.Name}, rules: scheduler.options.Rules(agentName, home), audit: scheduler.deps.Audit}}
	if scheduler.options.AccessNote != nil {
		result.note = scheduler.options.AccessNote(ctx, agentName, home) + "\n\n"
	}
	return result, nil
}

// Run ticks until ctx ends: one tick, then a wait of the poll interval, again and again.
func (scheduler *Scheduler) Run(ctx context.Context) {
	interval := max(scheduler.options.PollInterval, time.Second)
	for {
		scheduler.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// Tick fires every due schedule once and trims the audit log. A failure of one schedule does not stop the others;
// a failure of the tick itself is written to the audit log.
func (scheduler *Scheduler) Tick(ctx context.Context) {
	now := scheduler.options.Now()
	due, err := scheduler.deps.Due.Handle(ctx, now)
	if err != nil {
		slog.ErrorContext(ctx, "the scheduler could not list the due schedules", "error", err)
		scheduler.audit(ctx, fmt.Sprintf("[排程器錯誤] %v", err))
	}
	for _, row := range due {
		scheduler.fire(ctx, row, now)
	}
	scheduler.tickFollowups(ctx, now)
	if _, err := scheduler.deps.Trim.Handle(ctx); err != nil {
		slog.WarnContext(ctx, "could not trim the audit log", "error", err)
	}
}

func (scheduler *Scheduler) audit(ctx context.Context, line string) {
	if err := scheduler.deps.Audit.Handle(ctx, line); err != nil {
		slog.WarnContext(ctx, "could not write the audit log", "error", err)
	}
}

// fire claims a due schedule and, when it won the claim, runs it. A rule that can no longer be read cancels the
// schedule; a run later than the allowed lateness is skipped.
func (scheduler *Scheduler) fire(ctx context.Context, row schedule.Schedule, now time.Time) {
	if row.NextRun == nil {
		return
	}
	dueAt := *row.NextRun
	advance, isReadable := scheduler.advance(ctx, row, now)
	claimed, err := scheduler.deps.Claim.Handle(ctx, row.ID, dueAt, advance)
	if err != nil {
		slog.ErrorContext(ctx, "could not claim the schedule", "id", row.ID, "error", err)
		return
	}
	if !claimed || !isReadable {
		return
	}
	if scheduler.refuses(row.ChatID) {
		slog.WarnContext(ctx, "skipped a schedule that targets a coworker group", "id", row.ID, "chat_id", row.ChatID)
		scheduler.audit(ctx, fmt.Sprintf("[排程 %s 略過] %s", entityref.Format(entityref.Schedule, row.ID), schedule.CoworkerTarget))
		scheduler.record(ctx, row, now, schedule.ResultSkipped, nil)
		return
	}
	slog.InfoContext(ctx, "schedule fires", "id", row.ID, "kind", row.Kind, "due_at", schedule.UTCText(dueAt))
	row.ThreadID = scheduler.thread(ctx, row.ChatID, row.ThreadID)
	if late := now.Sub(dueAt); late > scheduler.options.MaxLateness {
		_ = scheduler.report(ctx, row, fmt.Sprintf("排程 %s（%s）錯過了：原定 %s UTC，晚了 %s，這次跳過。下次照常。", entityref.Format(entityref.Schedule, row.ID), label(row), schedule.UTCText(dueAt), humanDuration(late)))
		scheduler.record(ctx, row, now, schedule.ResultSkipped, nil)
		return
	}
	outcome, err := scheduler.execute(ctx, row)
	scheduler.finish(ctx, row, now, outcome, err)
}

func (scheduler *Scheduler) refuses(chatID int64) bool {
	return scheduler.options.Refuses != nil && scheduler.options.Refuses(chatID)
}

// thread is the topic a run of a row of chatID is delivered to. A run resolves it once at its start and puts it in its
// copy of the row, which every message, file, prompt and reply key of the run reads.
func (scheduler *Scheduler) thread(ctx context.Context, chatID int64, threadID *int64) *int64 {
	if scheduler.deps.Threads == nil {
		return threadID
	}
	return scheduler.deps.Threads.Resolve(ctx, chatID, threadID)
}

// advance decides how a claimed schedule moves on: a one-time schedule is done, a recurring one gets its next run,
// and one whose cron cannot be read is done and written to the audit log (isReadable is false then).
func (scheduler *Scheduler) advance(ctx context.Context, row schedule.Schedule, now time.Time) (schedule.Advance, bool) {
	if !row.IsRecurring {
		return schedule.Advance{IsDone: true}, true
	}
	next, isFuture, err := schedule.NextAfter(true, row.Cron, now)
	if err != nil || !isFuture {
		reason := "沒有下一次"
		if err != nil {
			reason = err.Error()
		}
		slog.WarnContext(ctx, "the schedule rule is broken, cancelling it", "id", row.ID, "error", reason)
		scheduler.audit(ctx, fmt.Sprintf("[排程 %s 已取消] %s", entityref.Format(entityref.Schedule, row.ID), reason))
		return schedule.Advance{IsDone: true}, false
	}
	return schedule.Advance{NextRun: next}, true
}

// outcome is how a run ended: delivered, or failed after the chat was told.
type outcome struct {
	failed bool
	detail string
}

func delivered(sent error) outcome {
	if sent != nil {
		return outcome{failed: true, detail: "訊息送出失敗：" + redactBotToken(sent.Error())}
	}
	return outcome{}
}

// execute runs one schedule: a static one sends its text, an agent one runs a session.
func (scheduler *Scheduler) execute(ctx context.Context, row schedule.Schedule) (outcome, error) {
	if row.Kind == schedule.KindStatic {
		return delivered(scheduler.report(ctx, row, row.Prompt)), nil
	}
	return scheduler.runAgent(ctx, row)
}

// finish tells the chat about a failed run and records how the run ended.
func (scheduler *Scheduler) finish(ctx context.Context, row schedule.Schedule, at time.Time, result outcome, err error) {
	switch {
	case err != nil:
		scheduler.reportFailure(ctx, row, err)
		detail := failureDetail(err)
		scheduler.record(ctx, row, at, schedule.ResultFailed, &detail)
	case result.failed:
		scheduler.record(ctx, row, at, schedule.ResultFailed, &result.detail)
	default:
		scheduler.record(ctx, row, at, schedule.ResultOK, nil)
	}
}

// record writes the latest run of a schedule; a failure to write is only logged.
func (scheduler *Scheduler) record(ctx context.Context, row schedule.Schedule, at time.Time, result string, detail *string) {
	if detail != nil {
		summary := string([]rune(*detail)[:min(len([]rune(*detail)), lastErrorLimit)])
		detail = &summary
	}
	if err := scheduler.deps.Record.Handle(ctx, row.ID, at, result, detail); err != nil {
		slog.ErrorContext(ctx, "could not record the run of a schedule", "id", row.ID, "error", err)
	}
}

// ExecuteNow runs an active schedule at once, paused or not, without moving its next run or changing its status,
// and answers with the text the brain reads.
func (scheduler *Scheduler) ExecuteNow(ctx context.Context, id int64) string {
	row, err := scheduler.deps.Get.Handle(ctx, id)
	var missing *schedule.NotFoundError
	switch {
	case errors.As(err, &missing):
		return fmt.Sprintf("錯誤：找不到排程 %s。", entityref.Format(entityref.Schedule, id))
	case err != nil:
		return "錯誤：" + err.Error()
	case row.Status != schedule.StatusActive:
		return fmt.Sprintf("錯誤：排程 %s 不是 active（目前 %s）。", entityref.Format(entityref.Schedule, id), row.Status)
	case scheduler.refuses(row.ChatID):
		return "錯誤：" + schedule.CoworkerTarget
	}
	slog.InfoContext(ctx, "schedule is run by hand", "id", row.ID, "kind", row.Kind)
	row.ThreadID = scheduler.thread(ctx, row.ChatID, row.ThreadID)
	result, err := scheduler.execute(ctx, row)
	scheduler.finish(ctx, row, scheduler.options.Now(), result, err)
	if err != nil {
		var timeout *domain.TimeoutError
		if errors.As(err, &timeout) {
			return fmt.Sprintf("錯誤：排程 %s 執行逾時（%s，超過 %d 秒無活動），已終止並清理底層 process。", entityref.Format(entityref.Schedule, row.ID), timeout.Phase, timeout.Seconds)
		}
		return fmt.Sprintf("錯誤：排程 %s 執行失敗：%v", entityref.Format(entityref.Schedule, row.ID), err)
	}
	return fmt.Sprintf("已執行排程 %s（%s）。", entityref.Format(entityref.Schedule, row.ID), row.Title)
}

func label(row schedule.Schedule) string {
	if row.Title == "" {
		return entityref.Format(entityref.Schedule, row.ID)
	}
	return row.Title
}

// humanDuration reads a lateness as minutes, hours or days.
func humanDuration(delta time.Duration) string {
	minutes := int64(delta / time.Minute)
	if minutes < 60 {
		return fmt.Sprintf("%d 分鐘", minutes)
	}
	hours := minutes / 60
	if hours < 24 {
		return fmt.Sprintf("%d 小時 %d 分鐘", hours, minutes%60)
	}
	return fmt.Sprintf("%d 天 %d 小時", hours/24, hours%24)
}

// failureDetail is the failure notice text and what is stored as the reason: a login hint, then the error.
func failureDetail(err error) string {
	text := err.Error()
	if hint := domain.LoginHint(text); hint != "" {
		return hint + "\n" + text
	}
	return text
}

var (
	botTokenInURL = regexp.MustCompile(`bot\d+:[A-Za-z0-9_-]+`)
	bareBotToken  = regexp.MustCompile(`\d{6,}:[A-Za-z0-9_-]{20,}`)
)

// redactBotToken hides a bot token a platform error may quote with its request URL.
func redactBotToken(text string) string {
	return bareBotToken.ReplaceAllString(botTokenInURL.ReplaceAllString(text, "bot***"), "***")
}

// send delivers text to the chat of the schedule, cut to the platform limit.
func (scheduler *Scheduler) send(ctx context.Context, row schedule.Schedule, text string, format chat.Format) error {
	return scheduler.sendTo(hometopic.To(ctx, hometopic.Todos), row.ChatID, row.ThreadID, text, format)
}

// sendTo delivers text to a chat and thread, cut to the platform limit.
func (scheduler *Scheduler) sendTo(ctx context.Context, chatID int64, threadID *int64, text string, format chat.Format) error {
	_, err := scheduler.options.Messenger.Send(ctx, chat.SendRequest{
		ChatID: strconv.FormatInt(chatID, 10), ThreadID: threadText(threadID),
		Text: brain.Fit(text, scheduler.options.Messenger.MaxMessageLength()), Format: format,
	})
	return err
}

// threadText is the thread identifier as the chat platform takes it, or nil for the main conversation.
func threadText(threadID *int64) *string {
	if threadID == nil {
		return nil
	}
	value := strconv.FormatInt(*threadID, 10)
	return &value
}

// report sends a plain notice to the chat of the schedule.
func (scheduler *Scheduler) report(ctx context.Context, row schedule.Schedule, text string) error {
	err := scheduler.send(ctx, row, text, chat.FormatPlain)
	if err != nil {
		slog.ErrorContext(ctx, "could not send the schedule notice", "id", row.ID, "error", err)
	}
	return err
}

func (scheduler *Scheduler) reportFailure(ctx context.Context, row schedule.Schedule, err error) {
	slog.ErrorContext(ctx, "schedule run failed", "id", row.ID, "error", err)
	_ = scheduler.report(ctx, row, fmt.Sprintf("排程 %s（%s）觸發失敗：\n%s", entityref.Format(entityref.Schedule, row.ID), label(row), failureDetail(err)))
}
