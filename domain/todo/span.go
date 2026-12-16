package todo

import (
	"time"

	"pkg/taipei"
)

// Span phases.
const (
	// PhaseInProgress is a doing todo with a start.
	PhaseInProgress = "in_progress"
	// PhasePlanned is an open todo whose start is later than now.
	PhasePlanned = "planned"
	// PhaseShouldStart is an open todo whose start is not later than now.
	PhaseShouldStart = "should_start"
	// PhaseDueOnly is a todo without a start, or a done one.
	PhaseDueOnly = "due_only"
)

// Span is the run of Taiwan dates a todo covers on the calendar.
type Span struct {
	// Start and End are YYYY-MM-DD, End not before Start.
	Start, End string
	// OpenEnd is a span without a due date that runs to today.
	OpenEnd bool
	// OverdueFrom is the first overdue date (YYYY-MM-DD), empty when the todo is not overdue.
	OverdueFrom string
	Phase       string
}

// Covers reports whether the span has at least one date from from through to (YYYY-MM-DD).
func (span Span) Covers(from, to string) bool { return span.Start <= to && span.End >= from }

// SpanAt is the calendar span of the todo at now, and false when it has none (cancelled, or neither start nor
// due date). A done todo is its due date alone. An open or doing todo with a start runs from the start to the
// due date, to today when the due date is before today (the dates after the due date overdue; the start alone when it is after today), and to today
// with OpenEnd when it has no due date and the start is not after today; a start after today without a due date
// is that date alone. A todo without a start is its due date alone.
func (todo Todo) SpanAt(now time.Time) (Span, bool) {
	if todo.Status == StatusCancelled {
		return Span{}, false
	}
	if todo.Status == StatusDone || todo.StartAt == nil {
		if todo.DueAt == nil {
			return Span{}, false
		}
		due := todo.DueAt.Date()
		return Span{Start: due, End: due, Phase: PhaseDueOnly}, true
	}
	today := taipei.In(now).Format(dateLayout)
	start := todo.StartAt.Date()
	span := Span{Start: start, End: start, Phase: startedPhase(todo, now)}
	switch {
	case todo.DueAt == nil && start <= today:
		span.End, span.OpenEnd = today, true
	case todo.DueAt == nil:
	case todo.DueAt.Date() < today:
		span.End = max(start, today)
		span.OverdueFrom = max(start, nextDate(todo.DueAt.Date()))
	default:
		span.End = max(start, todo.DueAt.Date())
	}
	return span, true
}

func startedPhase(todo Todo, now time.Time) string {
	switch {
	case todo.Status == StatusDoing:
		return PhaseInProgress
	case todo.StartAt.Time().After(now):
		return PhasePlanned
	default:
		return PhaseShouldStart
	}
}

// nextDate is the date after a YYYY-MM-DD date.
func nextDate(date string) string {
	day, err := time.ParseInLocation(dateLayout, date, taipei.Location)
	if err != nil {
		return date
	}
	return day.AddDate(0, 0, 1).Format(dateLayout)
}
