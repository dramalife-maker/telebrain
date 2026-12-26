package studio

import (
	"context"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/studio"
)

// PublishingRepository is a studio.Repository that announces event.TopicStudios after each write that changed what the
// console shows: studios, sessions, tasks, the PM chat, worker output and events.
type PublishingRepository struct {
	studio.Repository
	publisher event.Publisher
}

var _ studio.Repository = (*PublishingRepository)(nil)

// NewPublishingRepository wraps repo; publisher may be nil.
func NewPublishingRepository(repo studio.Repository, publisher event.Publisher) *PublishingRepository {
	return &PublishingRepository{Repository: repo, publisher: publisher}
}

func (repo *PublishingRepository) publish() {
	if repo.publisher != nil {
		repo.publisher.Publish(event.TopicStudios)
	}
}

func (repo *PublishingRepository) after(err error, changed bool) {
	if err == nil && changed {
		repo.publish()
	}
}

// CreateStudio implements studio.Repository.
func (repo *PublishingRepository) CreateStudio(ctx context.Context, draft studio.Draft, now time.Time) (studio.Studio, error) {
	result, err := repo.Repository.CreateStudio(ctx, draft, now)
	repo.after(err, true)
	return result, err
}

// UpdateStudio implements studio.Repository.
func (repo *PublishingRepository) UpdateStudio(ctx context.Context, id int64, edit studio.Edit, now time.Time) (studio.Studio, error) {
	result, err := repo.Repository.UpdateStudio(ctx, id, edit, now)
	repo.after(err, true)
	return result, err
}

// SetStudioStatus implements studio.Repository.
func (repo *PublishingRepository) SetStudioStatus(ctx context.Context, id int64, status studio.Status, now time.Time) (studio.Studio, error) {
	result, err := repo.Repository.SetStudioStatus(ctx, id, status, now)
	repo.after(err, true)
	return result, err
}

// ResumeTask implements studio.Repository.
func (repo *PublishingRepository) ResumeTask(ctx context.Context, taskID int64, now time.Time) (studio.Task, error) {
	task, err := repo.Repository.ResumeTask(ctx, taskID, now)
	if err == nil {
		repo.publish()
	}
	return task, err
}

// CompleteTask implements studio.Repository.
func (repo *PublishingRepository) CompleteTask(ctx context.Context, taskID int64, now time.Time) (studio.Task, bool, error) {
	task, changed, err := repo.Repository.CompleteTask(ctx, taskID, now)
	repo.after(err, changed)
	return task, changed, err
}

// ReopenTask implements studio.Repository.
func (repo *PublishingRepository) ReopenTask(ctx context.Context, taskID int64, summary string, now time.Time) (studio.Task, error) {
	task, err := repo.Repository.ReopenTask(ctx, taskID, summary, now)
	repo.after(err, true)
	return task, err
}

// MarkRead implements studio.Repository.
func (repo *PublishingRepository) MarkRead(ctx context.Context, taskID int64, now time.Time) (bool, error) {
	changed, err := repo.Repository.MarkRead(ctx, taskID, now)
	repo.after(err, changed)
	return changed, err
}

// MarkStudioRead implements studio.Repository.
func (repo *PublishingRepository) MarkStudioRead(ctx context.Context, studioID int64, now time.Time) (bool, error) {
	changed, err := repo.Repository.MarkStudioRead(ctx, studioID, now)
	repo.after(err, changed)
	return changed, err
}

// OpenSession implements studio.Repository.
func (repo *PublishingRepository) OpenSession(ctx context.Context, session studio.NewSession, now time.Time) (studio.Session, error) {
	result, err := repo.Repository.OpenSession(ctx, session, now)
	repo.after(err, true)
	return result, err
}

// SetStatus implements studio.Repository.
func (repo *PublishingRepository) SetStatus(ctx context.Context, id int64, status studio.SessionStatus, now time.Time) (bool, error) {
	result, err := repo.Repository.SetStatus(ctx, id, status, now)
	repo.after(err, result)
	return result, err
}

// EndSession implements studio.Repository.
func (repo *PublishingRepository) EndSession(ctx context.Context, id int64, status studio.SessionStatus, last *studio.Event, now time.Time) (bool, error) {
	result, err := repo.Repository.EndSession(ctx, id, status, last, now)
	repo.after(err, result)
	return result, err
}

// CreateTask implements studio.Repository.
func (repo *PublishingRepository) CreateTask(ctx context.Context, task studio.NewTask, pmSessionID int64, now time.Time) (studio.Task, error) {
	result, err := repo.Repository.CreateTask(ctx, task, pmSessionID, now)
	repo.after(err, true)
	return result, err
}

// SetSteps implements studio.Repository.
func (repo *PublishingRepository) SetSteps(ctx context.Context, taskID, sessionID int64, steps []studio.Step, now time.Time) (studio.Task, error) {
	result, err := repo.Repository.SetSteps(ctx, taskID, sessionID, steps, now)
	repo.after(err, true)
	return result, err
}

// Ask implements studio.Repository.
func (repo *PublishingRepository) Ask(ctx context.Context, taskID, sessionID int64, question string, options []studio.Option, now time.Time) (studio.Task, error) {
	result, err := repo.Repository.Ask(ctx, taskID, sessionID, question, options, now)
	repo.after(err, true)
	return result, err
}

// Answer implements studio.Repository.
func (repo *PublishingRepository) Answer(ctx context.Context, taskID int64, choice *int, summary string, now time.Time) (studio.Task, error) {
	result, err := repo.Repository.Answer(ctx, taskID, choice, summary, now)
	repo.after(err, true)
	return result, err
}

// Rename implements studio.Repository.
func (repo *PublishingRepository) Rename(ctx context.Context, taskID int64, title string, now time.Time) (studio.Task, error) {
	result, err := repo.Repository.Rename(ctx, taskID, title, now)
	repo.after(err, true)
	return result, err
}

// StopTask implements studio.Repository.
func (repo *PublishingRepository) StopTask(ctx context.Context, draft studio.StopDraft, now time.Time) (studio.Stopped, bool, error) {
	result, changed, err := repo.Repository.StopTask(ctx, draft, now)
	repo.after(err, changed)
	return result, changed, err
}

// EndTask implements studio.Repository.
func (repo *PublishingRepository) EndTask(ctx context.Context, taskID int64, status studio.TaskStatus, last studio.Event, now time.Time) (bool, error) {
	result, err := repo.Repository.EndTask(ctx, taskID, status, last, now)
	repo.after(err, result)
	return result, err
}

// ReportTask implements studio.Repository.
func (repo *PublishingRepository) ReportTask(ctx context.Context, taskID int64, report studio.Event, now time.Time) (bool, error) {
	result, err := repo.Repository.ReportTask(ctx, taskID, report, now)
	repo.after(err, result)
	return result, err
}

// AppendMessage implements studio.Repository.
func (repo *PublishingRepository) AppendMessage(ctx context.Context, message studio.Message) (studio.Message, error) {
	result, err := repo.Repository.AppendMessage(ctx, message)
	repo.after(err, true)
	return result, err
}

// AppendLog implements studio.Repository.
func (repo *PublishingRepository) AppendLog(ctx context.Context, entry studio.LogEntry) (studio.LogEntry, error) {
	result, err := repo.Repository.AppendLog(ctx, entry)
	repo.after(err, result.ID != 0)
	return result, err
}

// AppendLogs implements studio.Repository.
func (repo *PublishingRepository) AppendLogs(ctx context.Context, entries []studio.LogEntry) ([]studio.LogEntry, error) {
	result, err := repo.Repository.AppendLogs(ctx, entries)
	repo.after(err, len(result) > 0)
	return result, err
}

// AppendEvent implements studio.Repository.
func (repo *PublishingRepository) AppendEvent(ctx context.Context, row studio.Event) (studio.Event, error) {
	result, err := repo.Repository.AppendEvent(ctx, row)
	repo.after(err, true)
	return result, err
}

// InterruptRunning implements studio.Repository.
func (repo *PublishingRepository) InterruptRunning(ctx context.Context, now time.Time) (studio.Interrupted, error) {
	result, err := repo.Repository.InterruptRunning(ctx, now)
	repo.after(err, result.Sessions > 0 || len(result.Tasks) > 0)
	return result, err
}

// Prune implements studio.Repository.
func (repo *PublishingRepository) Prune(ctx context.Context, logsBefore, before time.Time) (studio.Pruned, error) {
	result, err := repo.Repository.Prune(ctx, logsBefore, before)
	repo.after(err, result.Tasks > 0 || result.Sessions > 0 || result.Messages > 0)
	return result, err
}

// StartNext implements studio.Repository.
func (repo *PublishingRepository) StartNext(ctx context.Context, studioID int64, limits studio.Limits, now time.Time) (studio.Started, bool, error) {
	started, ok, err := repo.Repository.StartNext(ctx, studioID, limits, now)
	repo.after(err, ok)
	return started, ok, err
}

// DeleteTask implements studio.Repository.
func (repo *PublishingRepository) DeleteTask(ctx context.Context, taskID int64) error {
	err := repo.Repository.DeleteTask(ctx, taskID)
	repo.after(err, true)
	return err
}

// Handover implements studio.Repository.
func (repo *PublishingRepository) Handover(ctx context.Context, draft studio.HandoverDraft, now time.Time) (studio.Handover, error) {
	result, err := repo.Repository.Handover(ctx, draft, now)
	repo.after(err, true)
	return result, err
}
