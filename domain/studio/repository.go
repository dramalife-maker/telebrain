package studio

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrPMRunning is a PM opened for a studio that has a running one.
	ErrPMRunning = errors.New("這個工作室已有執行中的 PM")
	// ErrParentEnded is a sub-worker opened for a worker that is not a running worker of the same studio and task.
	ErrParentEnded = errors.New("子 worker 的上層 worker 已結束或不屬於同一件任務")
)

// Limits are the numbers a task start is checked against, counted in the write that starts it.
type Limits struct {
	// TasksPerStudio is the most tasks of one studio that run or wait for the owner with a running worker.
	TasksPerStudio int
}

// DefaultLimits are 2 tasks a studio; the PM and sub-workers are not counted.
var DefaultLimits = Limits{TasksPerStudio: 2}

// NewSession is a session to open. A PM has no ParentID and no TaskID; a worker has the PM it reports to and its task;
// a sub-worker has the worker that opened it and the same task. The session starts as running.
type NewSession struct {
	StudioID int64
	Role     Role
	ParentID *int64
	TaskID   *int64
	TaskText string
	Model    string
	Effort   string
}

// Started is a task that left the queue and the worker opened for it.
type Started struct {
	Task   Task
	Worker Session
}

// Interrupted is what a restart ended: how many sessions, and the tasks marked failed. AwaitingReport are the tasks
// whose worker had ended before the restart and that still wait for the PM's report; the restart leaves them as they
// are.
type Interrupted struct {
	Sessions       int
	Tasks          []Task
	AwaitingReport []Task
}

// Pruned counts the rows Prune deleted.
type Pruned struct {
	Logs, Events, Messages, Tasks, Sessions int64
}

// Repository stores the studio tables.
type Repository interface {
	// CreateStudio stores a studio with a cleaned draft as active. ErrName, ErrPurpose, ErrNameTaken or
	// ErrProjectNotFound otherwise.
	CreateStudio(ctx context.Context, draft Draft, now time.Time) (Studio, error)
	// UpdateStudio replaces the purpose, provider, PM model, PM effort and projects of a studio with a cleaned edit and
	// returns it; ErrNotFound, ErrPurpose or ErrProjectNotFound otherwise.
	UpdateStudio(ctx context.Context, id int64, edit Edit, now time.Time) (Studio, error)
	// SetStudioStatus pauses or resumes a studio and returns it; ErrNotFound when there is none.
	SetStudioStatus(ctx context.Context, id int64, status Status, now time.Time) (Studio, error)
	// Studio is the studio with the id, with its projects; ErrNotFound when there is none.
	Studio(ctx context.Context, id int64) (Studio, error)
	// Studios are all studios with their projects, oldest first.
	Studios(ctx context.Context) ([]Studio, error)

	// OpenSession stores a running PM or sub-worker: ErrPMRunning, ErrParentEnded, ErrTask, or ErrNotFound for a
	// studio that does not exist. Workers are opened by StartNext.
	OpenSession(ctx context.Context, session NewSession, now time.Time) (Session, error)
	// Session is the session with the id; ErrNotFound when there is none.
	Session(ctx context.Context, id int64) (Session, error)
	// Sessions are the sessions of a studio, oldest first.
	Sessions(ctx context.Context, studioID int64) ([]Session, error)
	// TaskSessions are the worker and sub-workers of a task, oldest first.
	TaskSessions(ctx context.Context, taskID int64) ([]Session, error)
	// RunningSessions are the sessions that have not ended, of all studios, oldest first.
	RunningSessions(ctx context.Context) ([]Session, error)
	// SetStatus moves a session that has not ended to status, writing the end time when the status is an ended one;
	// false for a session that has ended or is not there.
	SetStatus(ctx context.Context, id int64, status SessionStatus, now time.Time) (bool, error)
	// EndSession moves a session that has not ended to the ended status and stores its last event (nil for none) in the
	// same write; false, and nothing written, for a session that has ended or is not there.
	EndSession(ctx context.Context, id int64, status SessionStatus, last *Event, now time.Time) (bool, error)
	// SetAgentSession records the id the agent gave the session.
	SetAgentSession(ctx context.Context, id int64, agentSessionID string) error

	// CreateTask stores a queued task with an assigned event by the PM session.
	CreateTask(ctx context.Context, task NewTask, pmSessionID int64, now time.Time) (Task, error)
	// StartNext starts the oldest queued task of a studio when fewer than limits.TasksPerStudio tasks hold a slot and
	// the studio is not paused, opening its worker under the newest PM, in one write; false when nothing started.
	StartNext(ctx context.Context, studioID int64, limits Limits, now time.Time) (Started, bool, error)
	// ResumeTask puts a stopped task, or one whose last worker session a restart interrupted, back in the queue: status
	// queued, no start, no end, no wait, keeping its text, steps, title, events and source; one that waited for the owner
	// waits again with its question. ErrNotFound for a task that does not exist and
	// *NotResumableError for any other one.
	ResumeTask(ctx context.Context, taskID int64, now time.Time) (Task, error)
	// Resumable tells whether ResumeTask would resume the task.
	Resumable(ctx context.Context, taskID int64) (bool, error)
	// Task is the task with the id; ErrNotFound when there is none.
	Task(ctx context.Context, id int64) (Task, error)
	// Tasks are the tasks of a studio, oldest first.
	Tasks(ctx context.Context, studioID int64) ([]Task, error)
	// OpenTasks are the running and waiting tasks of all studios, and those that wait for the owner to mark them
	// complete.
	OpenTasks(ctx context.Context) ([]Task, error)
	// QueuedStudios are the studios that have a queued task.
	QueuedStudios(ctx context.Context) ([]int64, error)
	// SetSteps replaces the steps of an open task with a steps event; ErrSteps or ErrTaskNotOpen otherwise.
	SetSteps(ctx context.Context, taskID, sessionID int64, steps []Step, now time.Time) (Task, error)
	// Ask moves a running task to needs_you with its question; ErrQuestion, ErrQuestionPending or ErrTaskNotOpen.
	Ask(ctx context.Context, taskID, sessionID int64, question string, options []Option, now time.Time) (Task, error)
	// Answer moves a needs_you task back to running, keeping the chosen option and adding the wait to its waited
	// seconds, with an answered event; ErrNoQuestion or ErrChoice otherwise, and ErrDecisionHandled when the task no
	// longer waits on draft.DecisionID.
	Answer(ctx context.Context, draft AnswerDraft, now time.Time) (Task, error)
	// Rename replaces the title of a task with a renamed event; ErrTitle or ErrNotFound.
	Rename(ctx context.Context, taskID int64, title string, now time.Time) (Task, error)
	// StopTask marks a task that has not ended stopped, whose sessions the caller has ended, with a stopped event; with
	// owner messages it copies them into the studio's PM chat as Handover does and adds the coordinator message
	// StopLine, all in one write. False, and nothing written, for a task that had ended. ErrAwaitingReport for a running
	// task whose newest worker ended done, ErrNotFound for none.
	StopTask(ctx context.Context, draft StopDraft, now time.Time) (Stopped, bool, error)
	// EndTask moves a task that has not ended to an ended status with its last event; false when it had ended.
	EndTask(ctx context.Context, taskID int64, status TaskStatus, last Event, now time.Time) (bool, error)
	// ReportTask stores the report event of a task, marks the task done without a completion time (it then waits for
	// the owner) and keeps the event as its result; false when the task has a result or is not running, so a task that
	// waits for the owner or has ended takes no report.
	ReportTask(ctx context.Context, taskID int64, report Event, now time.Time) (bool, error)
	// CompleteTask sets the completion time of a task that waits for the owner to mark it complete; false when it was
	// marked already. ErrNotFound, or *TaskStatusError for a task in any other status.
	CompleteTask(ctx context.Context, taskID int64, now time.Time) (Task, bool, error)
	// ReopenTask puts a task that waits for the owner to mark it complete back in the queue: status queued, no start,
	// end, wait, answer or result, with a queued event of summary. ErrNotFound, or *TaskStatusError for any other task.
	ReopenTask(ctx context.Context, taskID int64, summary string, now time.Time) (Task, error)
	// DeleteTask deletes a task whose sessions all ended, with its sessions, events and logs.
	DeleteTask(ctx context.Context, taskID int64) error

	// AppendMessage stores a line of the PM chat; ErrMessage or ErrMessageTasks otherwise.
	AppendMessage(ctx context.Context, message Message) (Message, error)
	// Messages are the newest lines of a studio's PM chat before beforeID (0 for the newest), oldest first, at most limit.
	Messages(ctx context.Context, studioID, beforeID int64, limit int) ([]Message, error)
	// QueuePM stores a prompt that waits for the PM of a studio and returns it with its id.
	QueuePM(ctx context.Context, item PMItem) (PMItem, error)
	// PMQueue are the prompts that wait for the PMs, by studio and in order.
	PMQueue(ctx context.Context) ([]PMItem, error)
	// DropPM forgets a prompt the PM has handled; an unknown id is not an error.
	DropPM(ctx context.Context, id int64) error
	// PMWaiting is how many prompts wait for the PM of each studio that has any.
	PMWaiting(ctx context.Context) (map[int64]int, error)
	// OwnerMessages are the owner's messages of a studio's PM chat among ids, oldest first; other ids are left out.
	OwnerMessages(ctx context.Context, studioID int64, ids []int64) ([]Message, error)
	// HasHandover tells whether messageID is a handover of the coordinator in the studio's PM chat.
	HasHandover(ctx context.Context, studioID, messageID int64) (bool, error)
	// Handover stores a handover of the coordinator in one write: each owner message copied into the studio's PM chat
	// (one copied before is reused), the coordinator message and the prompt for the PM. ErrHandoverText,
	// ErrHandoverOwner, ErrMessage for an owner text that cannot be copied, or ErrNotFound for a studio that does not
	// exist.
	Handover(ctx context.Context, draft HandoverDraft, now time.Time) (Handover, error)
	// CoordinatorTasks are the tasks of a studio (0 for all) that have not ended, wait for the owner to mark them
	// complete or ended at or after endedSince: needs_you first, then those waiting to be marked complete, then running
	// and queued oldest first, then the ended ones newest first, at most limit.
	CoordinatorTasks(ctx context.Context, studioID int64, endedSince time.Time, limit int) ([]Task, error)
	// TaskCounts are how many tasks of each studio are queued, running, waiting for the owner (TaskNeedsYou) and
	// waiting to be marked complete (TaskReview).
	TaskCounts(ctx context.Context) (map[int64]map[TaskStatus]int, error)
	// AppendLogs stores lines of workers and sub-workers in one transaction, leaving out blank ones, and keeps the
	// newest MaxLogLines lines of each task.
	AppendLogs(ctx context.Context, entries []LogEntry) ([]LogEntry, error)
	// AppendLog stores a line of a worker's or sub-worker's log; a blank body stores nothing.
	AppendLog(ctx context.Context, entry LogEntry) (LogEntry, error)
	// Logs are the log lines of a task's sessions after afterID, oldest first, at most limit.
	Logs(ctx context.Context, taskID, afterID int64, limit int) ([]LogEntry, error)

	// AppendEvent validates and stores an event and moves the last event time of its session to the event's time.
	AppendEvent(ctx context.Context, event Event) (Event, error)
	// Events are the events of a session, oldest first.
	Events(ctx context.Context, sessionID int64) ([]Event, error)
	// TaskEvents are the events of a task, oldest first.
	TaskEvents(ctx context.Context, taskID int64) ([]Event, error)

	// InterruptRunning ends every running session as failed with an interrupted event "程式重啟", marks the running and
	// waiting tasks failed, and writes one system line and one notice per studio, in one write.
	InterruptRunning(ctx context.Context, now time.Time) (Interrupted, error)
	// Prune deletes log lines written before logsBefore, and events, PM lines, ended tasks and ended sessions older than
	// before, in one write; a task that waits for the owner to mark it complete and its sessions are kept, and so is the
	// question a task waits on.
	Prune(ctx context.Context, logsBefore, before time.Time) (Pruned, error)
	// Unread lists the reports the owner has not opened, oldest first, with the task and studio of each.
	Unread(ctx context.Context) ([]Unread, error)
	// MarkRead marks the report of a task as opened at now; false when it was opened already or the task has none.
	MarkRead(ctx context.Context, taskID int64, now time.Time) (bool, error)
	// MarkStudioRead marks every unread report of the studio as opened at now; false when there was none.
	MarkStudioRead(ctx context.Context, studioID int64, now time.Time) (bool, error)
	// Undelivered are the events to tell the coordinator of that were not delivered, oldest first.
	Undelivered(ctx context.Context) ([]Event, error)
	// MarkDelivered sets the delivery time of a notice that has none; false when there is nothing to change.
	MarkDelivered(ctx context.Context, eventID int64, now time.Time) (bool, error)

	// Decisions are the questions that wait for the owner, the one asked first at the top.
	Decisions(ctx context.Context) ([]Decision, error)
	// Decision is the question with the id when it waits for the owner; ErrDecisionHandled when it was answered or
	// replaced or its task ended, ErrNotFound for an id that is no question.
	Decision(ctx context.Context, id int64) (Decision, error)
}

// Unread is a report the owner has not opened: the task it finished and the studio of the task.
type Unread struct {
	StudioID int64
	TaskID   int64
}
