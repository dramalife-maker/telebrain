package heartbeat

import (
	"context"
	"time"
)

// Kind is the state a finding reports.
type Kind string

// Kinds of finding; the values are the ones heartbeat_notices.kind accepts.
const (
	DueSoon    Kind = "due_soon"
	Overdue    Kind = "overdue"
	DueToday   Kind = "due_today"
	InboxStale Kind = "inbox_stale"
	Stuck      Kind = "stuck"
	// Preview is the kind of the stored notices of the retired calendar preview; no finding has it.
	Preview  Kind = "preview"
	Briefing Kind = "briefing"
)

// Limits of the heartbeat messages.
const (
	// DailyCap is how many heartbeat messages may be delivered on one Taiwan day.
	DailyCap = 20
	// MaxFindingsPerMessage is how many findings one heartbeat turn lists; the rest wait for the next tick.
	MaxFindingsPerMessage = 10
	// NoticeRetentionDays is how long notices and deliveries are kept.
	NoticeRetentionDays = 30
)

// Finding is a fact the system found by itself. Subject is "todo:<id>", "advice:<id>" or "briefing:<YYYY-MM-DD>"; Facts
// is the one line the agent gets, or the lines of the briefing.
type Finding struct {
	Kind    Kind
	Subject string
	Facts   string
	// Covers, on a briefing, are the subjects of the todos and Advice its facts list.
	Covers []string
}

// Notice is the last time a finding of Kind about Subject was reported.
type Notice struct {
	Subject    string
	Kind       Kind
	NotifiedAt time.Time
}

// NoticeStore keeps what was reported.
type NoticeStore interface {
	// Notices is every stored notice.
	Notices(ctx context.Context) ([]Notice, error)
	// CountDelivered is how many messages were delivered on the Taiwan day of day.
	CountDelivered(ctx context.Context, day time.Time) (int, error)
	// RecordDelivery stores one delivered message and the notices of its findings, in one transaction.
	RecordDelivery(ctx context.Context, findings []Finding, at time.Time) error
	// RecordNotices stores the notices of findings without a delivered message: the briefing of a turn that sent
	// nothing is not tried again that day.
	RecordNotices(ctx context.Context, findings []Finding, at time.Time) error
	// Prune deletes the notices and deliveries from before the given time.
	Prune(ctx context.Context, before time.Time) error
}

// Source reads the data the preset checks look at.
type Source interface {
	Snapshot(ctx context.Context, now time.Time) (Snapshot, error)
}
