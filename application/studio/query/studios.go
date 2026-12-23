// Package query holds the read use cases of the studios.
package query

import (
	"context"
	"fmt"

	"telebrain/domain/studio"
)

// Summary is a studio as the list shows it: its state, the status of its running PM ("" for none), how many tasks have
// a running worker and how many wait for the owner (to answer or to mark them complete).
type Summary struct {
	studio.Studio
	State        studio.State
	PMStatus     studio.SessionStatus
	RunningTasks int
	NeedsYou     int
	// Unread is how many finished tasks have a report the owner has not opened.
	Unread int
	// PMWaiting is how many prompts wait for the PM; with no running PM and an active studio, the PM could not open.
	PMWaiting int
}

// ListStudios lists the studios.
type ListStudios struct {
	repo studio.Repository
}

// NewListStudios creates the use case on repo.
func NewListStudios(repo studio.Repository) *ListStudios { return &ListStudios{repo: repo} }

// Handle returns the studios, oldest first.
func (query *ListStudios) Handle(ctx context.Context) ([]Summary, error) {
	studios, err := query.repo.Studios(ctx)
	if err != nil {
		return nil, fmt.Errorf("list studios: %w", err)
	}
	running, err := query.repo.RunningSessions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list running studio sessions: %w", err)
	}
	open, err := query.repo.OpenTasks(ctx)
	if err != nil {
		return nil, fmt.Errorf("list open studio tasks: %w", err)
	}
	waiting, err := query.repo.PMWaiting(ctx)
	if err != nil {
		return nil, err
	}
	unread, err := query.repo.Unread(ctx)
	if err != nil {
		return nil, fmt.Errorf("list unread studio reports: %w", err)
	}
	summaries := make([]Summary, 0, len(studios))
	for _, row := range studios {
		summary := summarize(row, running, open)
		summary.PMWaiting = waiting[row.ID]
		summary.Unread = unreadOf(unread, row.ID)
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

func summarize(row studio.Studio, running []studio.Session, open []studio.Task) Summary {
	summary := Summary{Studio: row}
	own := make([]studio.Session, 0, len(running))
	for _, session := range running {
		if session.StudioID != row.ID {
			continue
		}
		own = append(own, session)
		if session.Role == studio.RolePM {
			summary.PMStatus = session.Status
		}
	}
	for _, task := range open {
		if task.StudioID == row.ID && (task.Status == studio.TaskNeedsYou || task.Reviewing()) {
			summary.NeedsYou++
		}
	}
	summary.State = studio.StateOf(row.Status, own)
	summary.RunningTasks = studio.RunningTasks(own)
	return summary
}

func unreadOf(unread []studio.Unread, studioID int64) int {
	count := 0
	for _, report := range unread {
		if report.StudioID == studioID {
			count++
		}
	}
	return count
}

// GetStudio reads one studio.
type GetStudio struct {
	repo studio.Repository
}

// NewGetStudio creates the use case on repo.
func NewGetStudio(repo studio.Repository) *GetStudio { return &GetStudio{repo: repo} }

// Handle returns the studio; studio.ErrNotFound when there is none.
func (query *GetStudio) Handle(ctx context.Context, id int64) (Summary, error) {
	row, err := query.repo.Studio(ctx, id)
	if err != nil {
		return Summary{}, err
	}
	sessions, err := query.repo.Sessions(ctx, id)
	if err != nil {
		return Summary{}, fmt.Errorf("list the sessions of studio %d: %w", id, err)
	}
	var running []studio.Session
	for _, session := range sessions {
		if session.Running() {
			running = append(running, session)
		}
	}
	tasks, err := query.repo.Tasks(ctx, id)
	if err != nil {
		return Summary{}, fmt.Errorf("list the tasks of studio %d: %w", id, err)
	}
	waiting, err := query.repo.PMWaiting(ctx)
	if err != nil {
		return Summary{}, err
	}
	unread, err := query.repo.Unread(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("list unread studio reports: %w", err)
	}
	summary := summarize(row, running, tasks)
	summary.PMWaiting = waiting[id]
	summary.Unread = unreadOf(unread, id)
	return summary, nil
}
