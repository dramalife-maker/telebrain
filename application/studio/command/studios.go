// Package command holds the write use cases of the studios the console starts.
package command

import (
	"context"
	"fmt"
	"slices"
	"time"

	"telebrain/application/studio/query"
	"telebrain/domain/studio"

	"pkg/taipei"
)

// Operator runs the studios: it makes them, gives them tasks and stops their sessions. *studio.Service of the services
// implements it; each method fails with that package's ErrNotRunning while the studios are not running.
type Operator interface {
	CreateStudio(ctx context.Context, draft studio.Draft) (studio.Studio, error)
	Assign(ctx context.Context, studioID int64, taskText string) (studio.Session, error)
	Stop(ctx context.Context, sessionID int64) (bool, error)
}

// ManageStudios is what the console does with studios.
type ManageStudios struct {
	operator Operator
	repo     studio.Repository
	now      func() time.Time
}

// NewManageStudios creates the use case.
func NewManageStudios(operator Operator, repo studio.Repository) *ManageStudios {
	return &ManageStudios{operator: operator, repo: repo, now: taipei.Now}
}

// WithClock is the use case with now in place of the real clock.
func (manage *ManageStudios) WithClock(now func() time.Time) *ManageStudios {
	manage.now = now
	return manage
}

// Create makes a studio and its folder.
func (manage *ManageStudios) Create(ctx context.Context, draft studio.Draft) (studio.Studio, error) {
	return manage.operator.CreateStudio(ctx, draft)
}

// Assign gives the studio a task and returns the window opened for it.
func (manage *ManageStudios) Assign(ctx context.Context, studioID int64, taskText string) (studio.Session, error) {
	return manage.operator.Assign(ctx, studioID, taskText)
}

// Stop stops a running session; false when it had ended already.
func (manage *ManageStudios) Stop(ctx context.Context, sessionID int64) (bool, error) {
	return manage.operator.Stop(ctx, sessionID)
}

// MarkRead records that the owner opened a report of the studio; it is studio.ErrNotFound for an event that is not one
// of the studio's listed reports. Opening a report again changes nothing.
func (manage *ManageStudios) MarkRead(ctx context.Context, studioID, eventID int64) error {
	if _, err := manage.repo.Studio(ctx, studioID); err != nil {
		return err
	}
	reports, err := manage.repo.Reports(ctx, studioID, query.ReportLimit)
	if err != nil {
		return fmt.Errorf("list the reports of studio %d: %w", studioID, err)
	}
	if !slices.ContainsFunc(reports, func(report studio.Event) bool { return report.ID == eventID }) {
		return studio.ErrNotFound
	}
	if _, err := manage.repo.MarkRead(ctx, eventID, manage.now()); err != nil {
		return fmt.Errorf("mark report %d read: %w", eventID, err)
	}
	return nil
}
