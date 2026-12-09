package schedule

import (
	"errors"
	"fmt"
	"time"

	"telebrain/domain/entityref"
)

// ErrNothingToChange is an edit that carries no field to change.
var ErrNothingToChange = errors.New("沒有帶任何要改的欄位")

// NotFoundError is a schedule id nothing is stored under.
type NotFoundError struct{ ID int64 }

// Error implements error.
func (err *NotFoundError) Error() string {
	return fmt.Sprintf("找不到排程 %s", entityref.Format(entityref.Schedule, err.ID))
}

// FinishedError is an action on a schedule that is already done.
type FinishedError struct {
	ID     int64
	Status string
}

// Error implements error.
func (err *FinishedError) Error() string {
	return fmt.Sprintf("排程 %s 已經是 %s", entityref.Format(entityref.Schedule, err.ID), err.Status)
}

// PauseResult is what pausing a schedule did.
type PauseResult int

// Pause results.
const (
	Paused PauseResult = iota + 1
	AlreadyPaused
	PauseOfFinished
	PauseOfMissing
)

// ResumeResult is what resuming a schedule did: Next is the next run of a resumed schedule or the one a schedule
// that was not paused already has, and Message explains ResumeBadRule.
type ResumeResult struct {
	Kind    ResumeKind
	Next    *time.Time
	Message string
}

// ResumeKind is the outcome of resuming a schedule.
type ResumeKind int

// Resume kinds.
const (
	Resumed ResumeKind = iota + 1
	NotPaused
	ResumeExpired
	ResumeBadRule
	ResumeOfFinished
	ResumeOfMissing
)
