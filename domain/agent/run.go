package agent

import "context"

// RunKind names the job of an AI turn in the usage log. The caller of a prompt states it with WithRunKind.
type RunKind string

// The run kinds. A turn whose caller states none is RunUnknown.
const (
	RunAdviceAnalysis   RunKind = "advice_analysis"
	RunAdviceReeval     RunKind = "advice_reeval"
	RunAdviceDiscussion RunKind = "advice_discussion"
	RunDigestClassify   RunKind = "digest_classify"
	RunDigestSummary    RunKind = "digest_summary"
	RunAdviceScreen     RunKind = "advice_screen"
	RunHabitLearning    RunKind = "habit_learning"
	RunHeartbeat        RunKind = "heartbeat"
	RunMemoryNotice     RunKind = "memory_notice"
	RunFollowupResult   RunKind = "followup_result"
	RunFollowupPoll     RunKind = "followup_poll"
	RunSchedule         RunKind = "schedule"
	RunSessionOpen      RunKind = "session_open"
	RunSessionSummary   RunKind = "session_summary"
	RunChat             RunKind = "chat"
	RunCoworker         RunKind = "coworker"
	RunScheduleDraft    RunKind = "schedule_draft"
	RunTodosyncSuggest  RunKind = "todosync_suggest"
	RunStudioWindow     RunKind = "studio_window"
	RunStudioWorker     RunKind = "studio_worker"
	RunStudioResult     RunKind = "studio_result"
	RunUnknown          RunKind = "unknown"
)

// RunKinds is every run kind, RunUnknown last.
var RunKinds = []RunKind{
	RunAdviceAnalysis, RunAdviceReeval, RunAdviceDiscussion, RunAdviceScreen, RunDigestClassify, RunDigestSummary, RunHabitLearning, RunHeartbeat,
	RunMemoryNotice, RunFollowupResult, RunFollowupPoll, RunSchedule, RunSessionOpen, RunSessionSummary, RunChat,
	RunCoworker, RunScheduleDraft, RunTodosyncSuggest, RunStudioWindow, RunStudioWorker, RunStudioResult, RunUnknown,
}

type runKindKey struct{}

// WithRunKind returns a context whose AI turns are logged as kind.
func WithRunKind(ctx context.Context, kind RunKind) context.Context {
	return context.WithValue(ctx, runKindKey{}, kind)
}

// RunKindOf is the kind stated for the AI turns of ctx, RunUnknown when none is.
func RunKindOf(ctx context.Context) RunKind {
	if kind, ok := ctx.Value(runKindKey{}).(RunKind); ok && kind != "" {
		return kind
	}
	return RunUnknown
}

// ScheduleRef is the agent schedule that runs a turn: its id and its title at run time.
type ScheduleRef struct {
	ID    int64
	Title string
}

type scheduleRefKey struct{}

// WithScheduleRef returns a context whose AI turns are recorded as run by the schedule ref.
func WithScheduleRef(ctx context.Context, ref ScheduleRef) context.Context {
	return context.WithValue(ctx, scheduleRefKey{}, ref)
}

// ScheduleRefOf is the schedule stated for the AI turns of ctx; false when none is.
func ScheduleRefOf(ctx context.Context) (ScheduleRef, bool) {
	ref, ok := ctx.Value(scheduleRefKey{}).(ScheduleRef)
	return ref, ok
}

// StudioRef is the studio that runs a turn: its id and its name at run time.
type StudioRef struct {
	ID   int64
	Name string
}

type studioRefKey struct{}

// WithStudioRef returns a context whose AI turns are recorded as run in the studio ref.
func WithStudioRef(ctx context.Context, ref StudioRef) context.Context {
	return context.WithValue(ctx, studioRefKey{}, ref)
}

// StudioRefOf is the studio stated for the AI turns of ctx; false when none is.
func StudioRefOf(ctx context.Context) (StudioRef, bool) {
	ref, ok := ctx.Value(studioRefKey{}).(StudioRef)
	return ref, ok
}

// Usage is the token counts a backend reports for a turn; a nil count was not reported. InputIncludesCache is true
// when InputTokens counts the cache-read tokens too.
type Usage struct {
	InputTokens        *int64
	OutputTokens       *int64
	CacheReadTokens    *int64
	CacheWriteTokens   *int64
	InputIncludesCache bool
}
