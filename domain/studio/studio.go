// Package studio is the studio system: a studio is a named place where the owner hands over a task to an AI window
// session, which opens worker sessions and returns one short report. This package holds the records and their limits.
package studio

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits of the fields, in characters.
const (
	MaxNameChars    = 40
	MaxPurposeChars = 200
	MaxTaskChars    = 2000
	MaxTitleChars   = 100
	MaxSummaryChars = 200
	// MaxReportJSONChars is the longest report_json an event holds.
	MaxReportJSONChars = 4000
)

var (
	// ErrName is a studio name that is blank or longer than MaxNameChars.
	ErrName = errors.New("工作室名稱必須是 1 到 40 字")
	// ErrPurpose is a purpose longer than MaxPurposeChars.
	ErrPurpose = errors.New("工作室用途最多 200 字")
	// ErrTask is a task that is blank or longer than MaxTaskChars.
	ErrTask = errors.New("任務必須是 1 到 2000 字")
	// ErrNameTaken is a studio name another studio has, whatever the letter case.
	ErrNameTaken = errors.New("已有同名的工作室")
	// ErrNotFound is a studio or session id nothing has.
	ErrNotFound = errors.New("找不到工作室或 session")
	// ErrNotRunning is a request made while the studios are not running.
	ErrNotRunning = errors.New("工作室尚未就緒")
)

// ModelRefused is a window model or effort the model rules refuse; the text names the value.
type ModelRefused struct{ Cause error }

func (refused *ModelRefused) Error() string { return refused.Cause.Error() }

func (refused *ModelRefused) Unwrap() error { return refused.Cause }

// Status is the state of a studio.
type Status string

// Statuses of a studio. Busy, idle and stuck are derived from its sessions and not stored.
const (
	StatusActive Status = "active"
	StatusPaused Status = "paused"
)

// Valid reports whether the status is active or paused.
func (status Status) Valid() bool { return status == StatusActive || status == StatusPaused }

// Draft is what the owner gives to create a studio. WindowModel and WindowEffort are empty for the global setting.
type Draft struct {
	Name         string
	Purpose      string
	WindowModel  string
	WindowEffort string
}

// Clean returns the draft with its texts trimmed, or ErrName or ErrPurpose.
func (draft Draft) Clean() (Draft, error) {
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Purpose = strings.TrimSpace(draft.Purpose)
	draft.WindowModel = strings.TrimSpace(draft.WindowModel)
	draft.WindowEffort = strings.TrimSpace(draft.WindowEffort)
	if length := utf8.RuneCountInString(draft.Name); length < 1 || length > MaxNameChars {
		return Draft{}, ErrName
	}
	if utf8.RuneCountInString(draft.Purpose) > MaxPurposeChars {
		return Draft{}, ErrPurpose
	}
	return draft, nil
}

// Studio is one row of studios. Its folder is <agent home>/studios/<ID>/.
type Studio struct {
	ID           int64
	Name         string
	Purpose      string
	WindowModel  string
	WindowEffort string
	Status       Status
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Role is what a session does in a studio.
type Role string

// Roles of a session: the window takes the task and the workers do it.
const (
	RoleWindow Role = "window"
	RoleWorker Role = "worker"
)

// Valid reports whether the role is window or worker.
func (role Role) Valid() bool { return role == RoleWindow || role == RoleWorker }

// SessionStatus is the state of a session.
type SessionStatus string

// Statuses of a session. A session runs from its start until it is done, failed or stopped.
const (
	SessionIdle    SessionStatus = "idle"
	SessionRunning SessionStatus = "running"
	SessionBlocked SessionStatus = "blocked"
	SessionDone    SessionStatus = "done"
	SessionFailed  SessionStatus = "failed"
	SessionStopped SessionStatus = "stopped"
)

// Valid reports whether the status is one of the six.
func (status SessionStatus) Valid() bool {
	switch status {
	case SessionIdle, SessionRunning, SessionBlocked, SessionDone, SessionFailed, SessionStopped:
		return true
	}
	return false
}

// Ended reports whether the status is done, failed or stopped.
func (status SessionStatus) Ended() bool {
	return status == SessionDone || status == SessionFailed || status == SessionStopped
}

// Session is one row of studio_sessions. A worker has the window it belongs to as ParentID; a window has none. Task is
// the title and TaskText the text the owner or the window gave. ACPSessionID is nil until the agent names the session.
// EndedAt is set exactly when Status is ended.
type Session struct {
	ID           int64
	StudioID     int64
	Role         Role
	ParentID     *int64
	Task         string
	TaskText     string
	Model        string
	Effort       string
	ACPSessionID *string
	Status       SessionStatus
	StartedAt    time.Time
	EndedAt      *time.Time
	LastEventAt  time.Time
}

// Running reports whether the session has not ended, whether it is in a turn, idle or blocked.
func (session Session) Running() bool { return session.EndedAt == nil }

// CleanTask returns the task text without the spaces around it, or ErrTask.
func CleanTask(text string) (string, error) {
	text = strings.TrimSpace(text)
	if length := utf8.RuneCountInString(text); length < 1 || length > MaxTaskChars {
		return "", ErrTask
	}
	return text, nil
}

// TaskTitle is the first non-blank line of the task text, trimmed and cut to MaxTitleChars characters.
func TaskTitle(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return string([]rune(line)[:min(MaxTitleChars, utf8.RuneCountInString(line))])
		}
	}
	return ""
}
