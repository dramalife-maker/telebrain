// Package command holds the write use cases of the studios the console starts.
package command

import (
	"context"
	"time"

	"telebrain/domain/studio"
)

// Operator runs the studios: it makes them, talks to their PMs and runs their tasks. *studio.Service of the services
// implements it; each method fails with that package's ErrNotRunning while the studios are not running.
type Operator interface {
	CreateStudio(ctx context.Context, draft studio.Draft) (studio.Studio, error)
	UpdateStudio(ctx context.Context, id int64, edit studio.Edit) (studio.Studio, error)
	OwnerMessage(ctx context.Context, studioID int64, body string) (studio.Message, error)
	RestartPM(ctx context.Context, studioID int64) (bool, error)
	SetPaused(ctx context.Context, studioID int64, paused bool) (studio.Studio, error)
	Answer(ctx context.Context, taskID int64, choice int) (studio.Task, error)
	OwnerToTask(ctx context.Context, taskID int64, text string) (studio.Task, error)
	AnswerDecision(ctx context.Context, id int64, answer studio.DecisionAnswer) (studio.Task, error)
	RenameTask(ctx context.Context, taskID int64, title string) (studio.Task, error)
	StopTask(ctx context.Context, taskID int64) (bool, error)
	ResumeTask(ctx context.Context, taskID int64) (studio.Task, error)
	CompleteTask(ctx context.Context, taskID int64) (studio.Task, error)
	DeleteTask(ctx context.Context, taskID int64) error
}

// ManageStudios is what the console does with studios.
type ManageStudios struct {
	operator Operator
	repo     studio.Repository
}

// NewManageStudios creates the use case.
func NewManageStudios(operator Operator, repo studio.Repository) *ManageStudios {
	return &ManageStudios{operator: operator, repo: repo}
}

// Create makes a studio and its folder.
func (manage *ManageStudios) Create(ctx context.Context, draft studio.Draft) (studio.Studio, error) {
	return manage.operator.CreateStudio(ctx, draft)
}

// Patch is what the owner changes of a studio; a nil field stays as it is.
type Patch struct {
	Purpose    *string
	ProviderID *int64
	PMModel    *string
	PMEffort   *string
	ProjectIDs *[]int64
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
	if patch.PMModel != nil {
		edit.WindowModel = *patch.PMModel
	}
	if patch.PMEffort != nil {
		edit.WindowEffort = *patch.PMEffort
	}
	if patch.ProjectIDs != nil {
		edit.ProjectIDs = *patch.ProjectIDs
	}
	return manage.operator.UpdateStudio(ctx, id, edit)
}

// Say sends the owner's message to the PM of a studio.
func (manage *ManageStudios) Say(ctx context.Context, studioID int64, body string) (studio.Message, error) {
	return manage.operator.OwnerMessage(ctx, studioID, body)
}

// RestartPM stops the PM of a studio; false when none runs.
func (manage *ManageStudios) RestartPM(ctx context.Context, studioID int64) (bool, error) {
	if _, err := manage.repo.Studio(ctx, studioID); err != nil {
		return false, err
	}
	return manage.operator.RestartPM(ctx, studioID)
}

// SetPaused pauses or resumes a studio.
func (manage *ManageStudios) SetPaused(ctx context.Context, studioID int64, paused bool) (studio.Studio, error) {
	return manage.operator.SetPaused(ctx, studioID, paused)
}

// Answer answers the open question of a task with the option numbered from 1.
func (manage *ManageStudios) Answer(ctx context.Context, taskID int64, option int) (studio.Task, error) {
	if option < 1 {
		return studio.Task{}, studio.ErrChoice
	}
	return manage.operator.Answer(ctx, taskID, option-1)
}

// TellTask sends the owner's words to the worker of a task.
func (manage *ManageStudios) TellTask(ctx context.Context, taskID int64, text string) (studio.Task, error) {
	return manage.operator.OwnerToTask(ctx, taskID, text)
}

// AnswerDecision answers the question with the id, and no other question of its task.
func (manage *ManageStudios) AnswerDecision(ctx context.Context, id int64, answer studio.DecisionAnswer) (studio.Task, error) {
	return manage.operator.AnswerDecision(ctx, id, answer)
}

// Rename changes the title of a task.
func (manage *ManageStudios) Rename(ctx context.Context, taskID int64, title string) (studio.Task, error) {
	return manage.operator.RenameTask(ctx, taskID, title)
}

// ResumeTask resumes a stopped task or one a restart interrupted and returns it as it is now.
func (manage *ManageStudios) ResumeTask(ctx context.Context, taskID int64) (studio.Task, error) {
	return manage.operator.ResumeTask(ctx, taskID)
}

// Complete marks a task that waits for the owner complete and returns it as it is now.
func (manage *ManageStudios) Complete(ctx context.Context, taskID int64) (studio.Task, error) {
	return manage.operator.CompleteTask(ctx, taskID)
}

// MarkRead marks the report of a task as opened and reports whether that changed anything; studio.ErrNotFound for no
// task.
func (manage *ManageStudios) MarkRead(ctx context.Context, taskID int64) (bool, error) {
	if _, err := manage.repo.Task(ctx, taskID); err != nil {
		return false, err
	}
	return manage.repo.MarkRead(ctx, taskID, time.Now())
}

// MarkAllRead marks every unread report of a studio as opened and reports whether that changed anything;
// studio.ErrNotFound for no studio.
func (manage *ManageStudios) MarkAllRead(ctx context.Context, studioID int64) (bool, error) {
	if _, err := manage.repo.Studio(ctx, studioID); err != nil {
		return false, err
	}
	return manage.repo.MarkStudioRead(ctx, studioID, time.Now())
}

// Stop stops a task; false when it had ended, studio.ErrAwaitingReport when its worker was done.
func (manage *ManageStudios) Stop(ctx context.Context, taskID int64) (bool, error) {
	return manage.operator.StopTask(ctx, taskID)
}

// Delete deletes a task, stopping it first.
func (manage *ManageStudios) Delete(ctx context.Context, taskID int64) error {
	return manage.operator.DeleteTask(ctx, taskID)
}
