package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// EventKind says what happened to a session.
type EventKind string

// Kinds of an event. A report is the one result a window hands to the coordinator; its summary holds the conclusion.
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
)

// Valid reports whether the kind is one of the nine.
func (kind EventKind) Valid() bool {
	switch kind {
	case EventAssigned, EventStarted, EventProgress, EventBlocked, EventDone, EventFailed, EventInterrupted, EventStopped, EventReport:
		return true
	}
	return false
}

// notifies reports whether an event of the kind can be one the coordinator is told of.
func (kind EventKind) notifies() bool {
	return kind == EventReport || kind == EventFailed || kind == EventInterrupted
}

// Event is one row of studio_events. ReportJSON, NeedsDecision and ReadAt belong to a report only; Notify marks an
// event the coordinator is to be told of, and DeliveredAt is when it was.
type Event struct {
	ID            int64
	StudioID      int64
	SessionID     int64
	Kind          EventKind
	Summary       string
	ReportJSON    *string
	NeedsDecision bool
	ReadAt        *time.Time
	Notify        bool
	DeliveredAt   *time.Time
	CreatedAt     time.Time
}

var errEvent = errors.New("工作室事件不合格")

// Validate returns an error when the event breaks a limit of the table: a known kind, a summary of 1 to
// MaxSummaryChars characters, report fields on a report only, a notice only for a report, a failure or an
// interruption, and a delivery only for a notice.
func (event Event) Validate() error {
	reject := func(reason string) error { return fmt.Errorf("%w：%s", errEvent, reason) }
	switch {
	case !event.Kind.Valid():
		return reject("不認得的種類 " + string(event.Kind))
	case utf8.RuneCountInString(strings.TrimSpace(event.Summary)) < 1 || utf8.RuneCountInString(event.Summary) > MaxSummaryChars:
		return reject("摘要必須是 1 到 200 字")
	case (event.Kind == EventReport) != (event.ReportJSON != nil):
		return reject("只有 report 有 report_json，report 一定有")
	case event.ReportJSON != nil && (!json.Valid([]byte(*event.ReportJSON)) || utf8.RuneCountInString(*event.ReportJSON) > MaxReportJSONChars):
		return reject("report_json 不是 JSON 或超過 4000 字")
	case event.Kind != EventReport && (event.NeedsDecision || event.ReadAt != nil):
		return reject("只有 report 有 needs_decision 與 read_at")
	case event.Notify && !event.Kind.notifies():
		return reject("這個種類不通知協調者")
	case event.DeliveredAt != nil && !event.Notify:
		return reject("沒有通知就沒有送達時間")
	}
	return nil
}
