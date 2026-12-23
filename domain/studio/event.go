package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// EventKind says what happened to a session or a task.
type EventKind string

// Kinds of an event. A report is the result the PM hands to the coordinator for a task; its summary holds the
// conclusion. Queued, steps, asked, answered and renamed are about a task; renewed is a PM that ended to be replaced;
// handover is what the PM did with a handover of the coordinator.
const (
	EventAssigned    EventKind = "assigned"
	EventStarted     EventKind = "started"
	EventProgress    EventKind = "progress"
	EventBlocked     EventKind = "blocked"
	EventDone        EventKind = "done"
	EventFailed      EventKind = "failed"
	EventInterrupted EventKind = "interrupted"
	EventStopped     EventKind = "stopped"
	EventReport      EventKind = "report"
	EventQueued      EventKind = "queued"
	EventSteps       EventKind = "steps"
	EventAsked       EventKind = "asked"
	EventAnswered    EventKind = "answered"
	EventRenamed     EventKind = "renamed"
	EventRenewed     EventKind = "renewed"
	EventHandover    EventKind = "handover"
)

// Valid reports whether the kind is one of the sixteen.
func (kind EventKind) Valid() bool {
	switch kind {
	case EventAssigned, EventStarted, EventProgress, EventBlocked, EventDone, EventFailed, EventInterrupted, EventStopped, EventReport,
		EventQueued, EventSteps, EventAsked, EventAnswered, EventRenamed, EventRenewed, EventHandover:
		return true
	}
	return false
}

// notifies reports whether an event of the kind can be one the coordinator is told of.
func (kind EventKind) notifies() bool {
	return kind == EventReport || kind == EventFailed || kind == EventInterrupted || kind == EventHandover || kind == EventAsked
}

// detailed reports whether an event of the kind can carry DetailJSON.
func (kind EventKind) detailed() bool { return kind == EventHandover || kind == EventAsked }

// Event is one row of studio_events. SessionID is 0 for an event of a task that no session wrote, such as a rename;
// TaskID is the task it is about, nil for an event of a PM alone or of the first version; one of them is set.
// ReportJSON, NeedsDecision and ReadAt belong to a report only; DetailJSON is the content of a handover (always) or of a
// question the coordinator is told of. Notify marks an event the coordinator is to be told of, and DeliveredAt is when
// it was.
type Event struct {
	ID            int64
	StudioID      int64
	SessionID     int64
	TaskID        *int64
	Kind          EventKind
	Summary       string
	ReportJSON    *string
	DetailJSON    *string
	NeedsDecision bool
	ReadAt        *time.Time
	Notify        bool
	DeliveredAt   *time.Time
	CreatedAt     time.Time
}

var errEvent = errors.New("工作室事件不合格")

// Validate returns an error when the event breaks a limit of the table: a known kind, a summary of 1 to
// MaxSummaryChars characters, report fields on a report only, details on a handover or a question only, a notice only
// for a report, a failure, an interruption, a handover or a question, and a delivery only for a notice.
func (event Event) Validate() error {
	reject := func(reason string) error { return fmt.Errorf("%w：%s", errEvent, reason) }
	switch {
	case !event.Kind.Valid():
		return reject("不認得的種類 " + string(event.Kind))
	case event.SessionID < 1 && event.TaskID == nil:
		return reject("沒有 session 也沒有任務")
	case utf8.RuneCountInString(strings.TrimSpace(event.Summary)) < 1 || utf8.RuneCountInString(event.Summary) > MaxSummaryChars:
		return reject(fmt.Sprintf("摘要必須是 1 到 %d 字", MaxSummaryChars))
	case (event.Kind == EventReport) != (event.ReportJSON != nil):
		return reject("只有 report 有 report_json，report 一定有")
	case event.ReportJSON != nil && (!json.Valid([]byte(*event.ReportJSON)) || utf8.RuneCountInString(*event.ReportJSON) > MaxReportJSONChars):
		return reject(fmt.Sprintf("report_json 不是 JSON 或超過 %d 字", MaxReportJSONChars))
	case event.DetailJSON != nil && (!event.Kind.detailed() || !json.Valid([]byte(*event.DetailJSON)) || utf8.RuneCountInString(*event.DetailJSON) > MaxReportJSONChars):
		return reject(fmt.Sprintf("detail_json 只屬於 handover 或 asked，必須是 %d 字內的 JSON", MaxReportJSONChars))
	case event.Kind == EventHandover && event.DetailJSON == nil:
		return reject("handover 一定有 detail_json")
	case event.Kind != EventReport && (event.NeedsDecision || event.ReadAt != nil):
		return reject("只有 report 有 needs_decision 與 read_at")
	case event.Notify && !event.Kind.notifies():
		return reject("這個種類不通知協調者")
	case event.DeliveredAt != nil && !event.Notify:
		return reject("沒有通知就沒有送達時間")
	}
	return nil
}
