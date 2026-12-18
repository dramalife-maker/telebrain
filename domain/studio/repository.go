package studio

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrWindowRunning is a window opened for a studio that has a running one.
	ErrWindowRunning = errors.New("這個工作室已有執行中的窗口")
	// ErrSessionLimit is a session opened while Limits.Sessions sessions run.
	ErrSessionLimit = errors.New("執行中的 session 已達上限")
	// ErrWorkerLimit is a worker opened while its studio runs Limits.WorkersPerStudio workers.
	ErrWorkerLimit = errors.New("這個工作室的 worker 已達上限")
	// ErrWindowEnded is a worker opened for a window that is not a running window of the same studio.
	ErrWindowEnded = errors.New("worker 的窗口已結束或不屬於這個工作室")
)

// Limits are the numbers of running sessions a new session is checked against, counted in the write that opens it.
type Limits struct {
	// Sessions is the most running sessions of all studios together, windows included.
	Sessions int
	// WorkersPerStudio is the most running workers of one studio.
	WorkersPerStudio int
}

// DefaultLimits are the limits of the first version: 3 sessions in all and 2 workers a studio.
var DefaultLimits = Limits{Sessions: 3, WorkersPerStudio: 2}

// NewSession is a session to open. A window has no ParentID and a worker has the window it belongs to. TaskText is
// what the owner or the window gave; the title is made from it. The session starts as running.
type NewSession struct {
	StudioID int64
	Role     Role
	ParentID *int64
	TaskText string
	Model    string
	Effort   string
}

// Repository stores the studio tables.
type Repository interface {
	// CreateStudio stores a studio with a cleaned draft as active. ErrName, ErrPurpose, ErrNameTaken or
	// ErrProjectNotFound otherwise.
	CreateStudio(ctx context.Context, draft Draft, now time.Time) (Studio, error)
	// UpdateStudio replaces the purpose, provider, window model, window effort and projects of a studio with a cleaned
	// edit and returns it; ErrNotFound, ErrPurpose or ErrProjectNotFound otherwise.
	UpdateStudio(ctx context.Context, id int64, edit Edit, now time.Time) (Studio, error)
	// Studio is the studio with the id, with its projects; ErrNotFound when there is none.
	Studio(ctx context.Context, id int64) (Studio, error)
	// Studios are all studios with their projects, oldest first.
	Studios(ctx context.Context) ([]Studio, error)

	// OpenSession stores a running session and checks limits in the same write: ErrWindowRunning, ErrSessionLimit,
	// ErrWorkerLimit, ErrWindowEnded, ErrTask, or ErrNotFound for a studio that does not exist.
	OpenSession(ctx context.Context, session NewSession, limits Limits, now time.Time) (Session, error)
	// Session is the session with the id; ErrNotFound when there is none.
	Session(ctx context.Context, id int64) (Session, error)
	// Sessions are the sessions of a studio, oldest first.
	Sessions(ctx context.Context, studioID int64) ([]Session, error)
	// RunningSessions are the sessions that have not ended, of all studios, oldest first.
	RunningSessions(ctx context.Context) ([]Session, error)
	// SetStatus moves a session that has not ended to status, writing the end time when the status is an ended one;
	// false for a session that has ended or is not there.
	SetStatus(ctx context.Context, id int64, status SessionStatus, now time.Time) (bool, error)
	// EndSession moves a session that has not ended to the ended status and stores its last event (nil for none) in the
	// same write, so a reader never sees the status without the event; false, and nothing written, for a session that
	// has ended or is not there. An event that is not valid is an error and leaves the session as it was.
	EndSession(ctx context.Context, id int64, status SessionStatus, last *Event, now time.Time) (bool, error)
	// SetAgentSession records the id the agent gave the session.
	SetAgentSession(ctx context.Context, id int64, agentSessionID string) error

	// AppendEvent validates and stores an event and moves the last event time of its session to the event's time.
	AppendEvent(ctx context.Context, event Event) (Event, error)
	// Events are the events of a session, oldest first.
	Events(ctx context.Context, sessionID int64) ([]Event, error)
	// Reports are the report events of a studio, newest first, at most limit.
	Reports(ctx context.Context, studioID int64, limit int) ([]Event, error)
	// UnreadDecisions is how many reports of a studio need a decision and have not been read.
	UnreadDecisions(ctx context.Context, studioID int64) (int, error)
	// MarkRead sets the read time of a report that has none; false when there is nothing to change.
	MarkRead(ctx context.Context, eventID int64, now time.Time) (bool, error)
	// InterruptRunning ends every session that has not ended as failed, each with an interrupted event "程式重啟" that is
	// to be told to the coordinator when the session is a window, in one write; it returns how many it ended.
	InterruptRunning(ctx context.Context, now time.Time) (int, error)
	// Prune deletes the events written before the time and the sessions that ended before it, a window only when no
	// session has it as parent, in one write; it returns how many of each.
	Prune(ctx context.Context, before time.Time) (events, sessions int64, err error)
	// Undelivered are the events to tell the coordinator of that were not delivered, oldest first.
	Undelivered(ctx context.Context) ([]Event, error)
	// MarkDelivered sets the delivery time of a notice that has none; false when there is nothing to change.
	MarkDelivered(ctx context.Context, eventID int64, now time.Time) (bool, error)
}
