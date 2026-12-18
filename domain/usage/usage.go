// Package usage is the record of every AI turn and the totals the console shows of it: runs, failures, reported tokens,
// tool calls and the duration of successful turns, by use and by backend, over a range of days.
package usage

import (
	"context"
	"time"

	agentdomain "telebrain/domain/agent"
)

// RetentionDays is how long a usage row is kept.
const RetentionDays = 90

// Run is one AI turn. A nil token count was not reported; InputTokens holds the input that was not read from the cache.
// ScheduleID and ScheduleTitle are set for the turns of an agent schedule only, StudioID and StudioName (the name when the
// turn ran) for the turns of a studio session only.
type Run struct {
	EndedAt          time.Time
	Kind             string
	ScheduleID       *int64
	ScheduleTitle    *string
	StudioID         *int64
	StudioName       *string
	Agent            string
	Model            string
	Effort           string
	DurationMS       int64
	OK               bool
	InputTokens      *int64
	OutputTokens     *int64
	CacheReadTokens  *int64
	CacheWriteTokens *int64
	ToolCalls        int64
}

// Reported says whether the backend reported tokens for the turn: input or output is known.
func (run Run) Reported() bool { return run.InputTokens != nil || run.OutputTokens != nil }

// Tokens is the token counts of a reported run, an unknown count read as 0.
func (run Run) Tokens() Tokens {
	tokens := Tokens{Input: valueOf(run.InputTokens), Output: valueOf(run.OutputTokens), CacheRead: valueOf(run.CacheReadTokens), CacheWrite: valueOf(run.CacheWriteTokens)}
	tokens.Total = tokens.Input + tokens.Output + tokens.CacheRead + tokens.CacheWrite
	return tokens
}

// NormalizedUsage is the token counts of usage as a Run stores them: a negative count reads as not reported, and the
// cache-read tokens are taken out of an input that includes them, never below 0.
func NormalizedUsage(usage *agentdomain.Usage) (input, output, cacheRead, cacheWrite *int64) {
	if usage == nil {
		return nil, nil, nil, nil
	}
	input, cacheRead = countOf(usage.InputTokens), countOf(usage.CacheReadTokens)
	if usage.InputIncludesCache && input != nil && cacheRead != nil {
		uncached := max(*input-*cacheRead, 0)
		input = &uncached
	}
	return input, countOf(usage.OutputTokens), cacheRead, countOf(usage.CacheWriteTokens)
}

// countOf is count, nil for a negative one.
func countOf(count *int64) *int64 {
	if count == nil || *count < 0 {
		return nil
	}
	return count
}

// Recorder stores the run of every AI turn.
type Recorder interface {
	Record(ctx context.Context, run Run) error
}

// Repository stores the ai_runs table.
type Repository interface {
	Recorder
	// Since is the runs that ended at or after since, oldest first.
	Since(ctx context.Context, since time.Time) ([]Run, error)
	// FirstEndedAt is the end of the oldest stored run; nil when there is none.
	FirstEndedAt(ctx context.Context) (*time.Time, error)
	// Prune deletes the runs that ended before before and returns how many it deleted.
	Prune(ctx context.Context, before time.Time) (int64, error)
}

// Tokens is a sum of token counts; Total is input plus output plus cache read plus cache write.
type Tokens struct {
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Total      int64
}

func (tokens *Tokens) add(other Tokens) {
	tokens.Input += other.Input
	tokens.Output += other.Output
	tokens.CacheRead += other.CacheRead
	tokens.CacheWrite += other.CacheWrite
	tokens.Total += other.Total
}

func valueOf(count *int64) int64 {
	if count == nil {
		return 0
	}
	return *count
}
