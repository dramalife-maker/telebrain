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
	UpdateStudio(ctx context.Context, id int64, edit studio.Edit) (studio.Studio, error)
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

// Patch is what the owner changes of a studio; a nil field stays as it is.
type Patch struct {
	Purpose      *string
	ProviderID   *int64
	WindowModel  *string
	WindowEffort *string
	ProjectIDs   *[]int64
}

// Update changes the fields the patch sets and keeps the others; the name does not change.
func (manage *ManageStudios) Update(ctx context.Context, id int64, patch Patch) (studio.Studio, error) {
	current, err := manage.repo.Studio(ctx, id)
	if err != nil {
		return studio.Studio{}, err
	}
	edit := studio.Edit{Purpose: current.Purpose, WindowModel: current.WindowModel, WindowEffort: current.WindowEffort, ProjectIDs: current.ProjectIDs}
	if current.ProviderID != nil {
		edit.ProviderID = *current.ProviderID
	}
	if patch.Purpose != nil {
		edit.Purpose = *patch.Purpose
	}
	if patch.ProviderID != nil {
		edit.ProviderID = *patch.ProviderID
	}
	if patch.WindowModel != nil {
		edit.WindowModel = *patch.WindowModel
	}
	if patch.WindowEffort != nil {
		edit.WindowEffort = *patch.WindowEffort
	}
	if patch.ProjectIDs != nil {
		edit.ProjectIDs = *patch.ProjectIDs
	}
	return manage.operator.UpdateStudio(ctx, id, edit)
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
