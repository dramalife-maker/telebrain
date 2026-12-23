package query

import (
	"context"
	"fmt"
	"slices"

	"telebrain/domain/studio"
)

// TaskView is a task with the summary of its newest event, "" when it has none, and whether its report is unread.
type TaskView struct {
	studio.Task
	Summary string
	// Unread is true while the report of the task has not been opened.
	Unread bool
}

// ListTasks lists the tasks of a studio.
type ListTasks struct {
	repo studio.Repository
}

// NewListTasks creates the use case on repo.
func NewListTasks(repo studio.Repository) *ListTasks { return &ListTasks{repo: repo} }

// Handle returns the tasks of the studio, oldest first; studio.ErrNotFound for a studio that does not exist.
func (query *ListTasks) Handle(ctx context.Context, studioID int64) ([]TaskView, error) {
	if _, err := query.repo.Studio(ctx, studioID); err != nil {
		return nil, err
	}
	tasks, err := query.repo.Tasks(ctx, studioID)
	if err != nil {
		return nil, fmt.Errorf("list the tasks of studio %d: %w", studioID, err)
	}
	views := make([]TaskView, 0, len(tasks))
	for _, task := range tasks {
		view, err := viewOf(ctx, query.repo, task)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func viewOf(ctx context.Context, repo studio.Repository, task studio.Task) (TaskView, error) {
	events, err := repo.TaskEvents(ctx, task.ID)
	if err != nil {
		return TaskView{}, fmt.Errorf("list the events of studio task %d: %w", task.ID, err)
	}
	view := TaskView{Task: task, Unread: unreadReport(events)}
	if len(events) > 0 {
		view.Summary = events[len(events)-1].Summary
	}
	return view, nil
}

// unreadReport tells whether events hold a report that has not been opened.
func unreadReport(events []studio.Event) bool {
	return slices.ContainsFunc(events, func(event studio.Event) bool { return event.Kind == studio.EventReport && event.ReadAt == nil })
}

// Result is the report of a task; Report is nil when the stored text cannot be read.
type Result struct {
	Event  studio.Event
	Report *studio.Report
}

// TaskDetail is a task with its events, oldest first, its result, whether its worker runs, and whether it can be
// resumed.
type TaskDetail struct {
	TaskView
	Events        []studio.Event
	Result        *Result
	WorkerRunning bool
	Resumable     bool
}

// GetTask reads one task.
type GetTask struct {
	repo studio.Repository
}

// NewGetTask creates the use case on repo.
func NewGetTask(repo studio.Repository) *GetTask { return &GetTask{repo: repo} }

// Handle returns the task; studio.ErrNotFound when there is none.
func (query *GetTask) Handle(ctx context.Context, id int64) (TaskDetail, error) {
	task, err := query.repo.Task(ctx, id)
	if err != nil {
		return TaskDetail{}, err
	}
	events, err := query.repo.TaskEvents(ctx, id)
	if err != nil {
		return TaskDetail{}, fmt.Errorf("list the events of studio task %d: %w", id, err)
	}
	detail := TaskDetail{TaskView: TaskView{Task: task, Unread: unreadReport(events)}, Events: events}
	if len(events) > 0 {
		detail.Summary = events[len(events)-1].Summary
	}
	for _, event := range events {
		if task.ResultEventID == nil || event.ID != *task.ResultEventID {
			continue
		}
		result := Result{Event: event}
		if event.ReportJSON != nil {
			if parsed, ok := studio.ParseReport(*event.ReportJSON); ok {
				result.Report = &parsed
			}
		}
		detail.Result = &result
	}
	sessions, err := query.repo.TaskSessions(ctx, id)
	if err != nil {
		return TaskDetail{}, fmt.Errorf("list the sessions of studio task %d: %w", id, err)
	}
	detail.WorkerRunning = slices.ContainsFunc(sessions, studio.Session.Running)
	if detail.Resumable, err = query.repo.Resumable(ctx, id); err != nil {
		return TaskDetail{}, fmt.Errorf("tell whether studio task %d can be resumed: %w", id, err)
	}
	return detail, nil
}

// TaskLog reads the worker output of a task.
type TaskLog struct {
	repo studio.Repository
}

// NewTaskLog creates the use case on repo.
func NewTaskLog(repo studio.Repository) *TaskLog { return &TaskLog{repo: repo} }

// Handle returns studio.LogPage entries of the task after afterID, oldest first; studio.ErrNotFound for no task.
func (query *TaskLog) Handle(ctx context.Context, taskID, afterID int64) ([]studio.LogEntry, error) {
	if _, err := query.repo.Task(ctx, taskID); err != nil {
		return nil, err
	}
	return query.repo.Logs(ctx, taskID, afterID, studio.LogPage)
}

// Card is a task as a PM message shows it, with the status it is shown with (Task.Shown); Deleted is true for a task
// that no longer exists.
type Card struct {
	TaskID   int64
	Deleted  bool
	Title    string
	Status   studio.TaskStatus
	Summary  string
	Question string
	Options  []studio.Option
	Unread   bool
}

// MessageView is a line of the PM conversation with the cards of its tasks.
type MessageView struct {
	studio.Message
	Cards []Card
}

// ListMessages reads the PM conversation of a studio.
type ListMessages struct {
	repo studio.Repository
}

// NewListMessages creates the use case on repo.
func NewListMessages(repo studio.Repository) *ListMessages { return &ListMessages{repo: repo} }

// Handle returns studio.MessagePage lines before beforeID (0 for the newest), oldest first; studio.ErrNotFound for a
// studio that does not exist.
func (query *ListMessages) Handle(ctx context.Context, studioID, beforeID int64) ([]MessageView, error) {
	if _, err := query.repo.Studio(ctx, studioID); err != nil {
		return nil, err
	}
	messages, err := query.repo.Messages(ctx, studioID, beforeID, studio.MessagePage)
	if err != nil {
		return nil, fmt.Errorf("list the messages of studio %d: %w", studioID, err)
	}
	tasks, err := query.repo.Tasks(ctx, studioID)
	if err != nil {
		return nil, fmt.Errorf("list the tasks of studio %d: %w", studioID, err)
	}
	byID := make(map[int64]studio.Task, len(tasks))
	for _, task := range tasks {
		byID[task.ID] = task
	}
	summaries, unread := map[int64]string{}, map[int64]bool{}
	views := make([]MessageView, 0, len(messages))
	for _, message := range messages {
		view := MessageView{Message: message}
		for _, id := range message.TaskIDs {
			task, ok := byID[id]
			if !ok {
				view.Cards = append(view.Cards, Card{TaskID: id, Deleted: true})
				continue
			}
			summary, known := summaries[id]
			if !known {
				taskView, err := viewOf(ctx, query.repo, task)
				if err != nil {
					return nil, err
				}
				summary = taskView.Summary
				summaries[id], unread[id] = summary, taskView.Unread
			}
			view.Cards = append(view.Cards, Card{
				TaskID: id, Title: task.Title, Status: task.Shown(), Summary: summary,
				Question: task.Question, Options: task.Options, Unread: unread[id],
			})
		}
		views = append(views, view)
	}
	return views, nil
}
