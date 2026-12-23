// Package studio is the studio system: a studio is a named place where the owner talks with a standing PM session, which
// opens a task for each piece of work, runs a worker on it and reports each task to the coordinator. This package holds
// the records and their limits. The PM is stored with the role "window" and runs with the run kind "studio_window",
// the names of the first version.
package studio

import (
	"errors"
	"fmt"
	"slices"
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
	ErrName = fmt.Errorf("工作室名稱必須是 1 到 %d 字", MaxNameChars)
	// ErrPurpose is a purpose longer than MaxPurposeChars.
	ErrPurpose = fmt.Errorf("工作室用途最多 %d 字", MaxPurposeChars)
	// ErrTask is a task that is blank or longer than MaxTaskChars.
	ErrTask = fmt.Errorf("任務必須是 1 到 %d 字", MaxTaskChars)
	// ErrNameTaken is a studio name another studio has, whatever the letter case.
	ErrNameTaken = errors.New("已有同名的工作室")
	// ErrNotFound is a studio or session id nothing has.
	ErrNotFound = errors.New("找不到工作室或 session")
	// ErrNotRunning is a request made while the studios are not running.
	ErrNotRunning = errors.New("工作室尚未就緒")
	// ErrProviderRequired is a studio made or edited with no AI Provider.
	ErrProviderRequired = errors.New("請選擇 AI Provider")
	// ErrProjectNotFound is a project id of a studio that no project has.
	ErrProjectNotFound = errors.New("選到的專案不存在")
)

// ProviderRefused is an AI Provider a studio may not be made or edited with; the text names it.
type ProviderRefused struct{ Cause error }

func (refused *ProviderRefused) Error() string { return refused.Cause.Error() }

func (refused *ProviderRefused) Unwrap() error { return refused.Cause }

// ModelRefused is a PM or worker model or effort the model rules refuse; the text names the value.
type ModelRefused struct{ Cause error }

func (refused *ModelRefused) Error() string { return refused.Cause.Error() }

func (refused *ModelRefused) Unwrap() error { return refused.Cause }

// Status is the state of a studio.
type Status string

// Statuses of a studio. Whether it is working or idle is derived from its sessions and not stored.
const (
	StatusActive Status = "active"
	StatusPaused Status = "paused"
)

// Valid reports whether the status is active or paused.
func (status Status) Valid() bool { return status == StatusActive || status == StatusPaused }

// Draft is what the owner gives to create a studio. WindowModel and WindowEffort are those of its PM, empty for the
// global setting.
// ProviderID is the AI Provider the sessions run on, 0 for none; ProjectIDs are the projects the studio may use.
type Draft struct {
	Name         string
	Purpose      string
	ProviderID   int64
	WindowModel  string
	WindowEffort string
	ProjectIDs   []int64
}

// Edit is what the owner changes of a studio; every field is the new value. The name does not change.
type Edit struct {
	Purpose      string
	ProviderID   int64
	WindowModel  string
	WindowEffort string
	ProjectIDs   []int64
}

// Clean returns the draft with its texts trimmed and its project ids sorted without repeats, or ErrName, ErrPurpose or
// ErrProjectNotFound for an id that is not positive.
func (draft Draft) Clean() (Draft, error) {
	draft.Name = strings.TrimSpace(draft.Name)
	if length := utf8.RuneCountInString(draft.Name); length < 1 || length > MaxNameChars {
		return Draft{}, ErrName
	}
	edit, err := Edit{Purpose: draft.Purpose, ProviderID: draft.ProviderID, WindowModel: draft.WindowModel, WindowEffort: draft.WindowEffort, ProjectIDs: draft.ProjectIDs}.Clean()
	if err != nil {
		return Draft{}, err
	}
	draft.Purpose, draft.ProviderID, draft.WindowModel, draft.WindowEffort, draft.ProjectIDs = edit.Purpose, edit.ProviderID, edit.WindowModel, edit.WindowEffort, edit.ProjectIDs
	return draft, nil
}

// Clean returns the edit with its texts trimmed and its project ids sorted without repeats, or ErrPurpose or
// ErrProjectNotFound for an id that is not positive.
func (edit Edit) Clean() (Edit, error) {
	edit.Purpose = strings.TrimSpace(edit.Purpose)
	edit.WindowModel = strings.TrimSpace(edit.WindowModel)
	edit.WindowEffort = strings.TrimSpace(edit.WindowEffort)
	if utf8.RuneCountInString(edit.Purpose) > MaxPurposeChars {
		return Edit{}, ErrPurpose
	}
	if edit.ProviderID < 0 {
		return Edit{}, ErrProviderRequired
	}
	ids := slices.Clone(edit.ProjectIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > 0 && ids[0] < 1 {
		return Edit{}, ErrProjectNotFound
	}
	edit.ProjectIDs = ids
	return edit, nil
}

// Studio is one row of studios. Its folder is <agent home>/studios/<ID>/.
type Studio struct {
	ID      int64
	Name    string
	Purpose string
	// ProviderID is the AI Provider of its sessions, nil for a studio made before it was kept.
	ProviderID   *int64
	ProjectIDs   []int64
	WindowModel  string
	WindowEffort string
	Status       Status
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Role is what a session does in a studio.
type Role string

// Roles of a session: the PM talks with the owner and opens tasks, a worker does one task. A sub-worker is a worker
// whose parent is a worker of the same task.
const (
	RolePM     Role = "window"
	RoleWorker Role = "worker"
)

// Valid reports whether the role is PM or worker.
func (role Role) Valid() bool { return role == RolePM || role == RoleWorker }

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

// Session is one row of studio_sessions. A worker has the PM that started it as ParentID and a sub-worker its worker;
// a PM has none. TaskID is the task of a worker or sub-worker, nil for a PM and for a session of the first version.
// Task is the title and TaskText the text it was given. ACPSessionID is nil until the agent names the session. EndedAt
// is set exactly when Status is ended.
type Session struct {
	ID           int64
	StudioID     int64
	Role         Role
	ParentID     *int64
	TaskID       *int64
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
