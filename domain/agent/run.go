package agent

import "context"

// RunKind names the job of an AI turn in the usage log. The caller of a prompt states it with WithRunKind.
type RunKind string

// The run kinds. A turn whose caller states none is RunUnknown.
const (
	RunAdviceAnalysis   RunKind = "advice_analysis"
	RunAdviceReeval     RunKind = "advice_reeval"
	RunAdviceAutoask    RunKind = "advice_autoask"
	RunAdviceDiscussion RunKind = "advice_discussion"
	RunDigestClassify   RunKind = "digest_classify"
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
	RunUnknown          RunKind = "unknown"
)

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

// Usage is the token counts a backend reports for a turn; a nil count was not reported.
type Usage struct {
	InputTokens      *int64
	OutputTokens     *int64
	CacheReadTokens  *int64
	CacheWriteTokens *int64
}
