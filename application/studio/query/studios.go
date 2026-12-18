// Package query holds the read use cases of the studios.
package query

import (
	"context"
	"fmt"

	"telebrain/domain/studio"
)

// ReportLimit is how many reports of a studio the detail lists, newest first.
const ReportLimit = 50

// Summary is a studio as the list shows it: its state, how many sessions run and how many reports that need a
// decision have not been opened.
type Summary struct {
	studio.Studio
	State          studio.State
	Running        int
	UnreadDecision int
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
	summaries := make([]Summary, 0, len(studios))
	for _, row := range studios {
		summary, err := summarize(ctx, query.repo, row, running)
		if err != nil {
			return nil, err
		}
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

func summarize(ctx context.Context, repo studio.Repository, row studio.Studio, running []studio.Session) (Summary, error) {
	own := make([]studio.Session, 0, len(running))
	for _, session := range running {
		if session.StudioID == row.ID {
			own = append(own, session)
		}
	}
	unread, err := repo.UnreadDecisions(ctx, row.ID)
	if err != nil {
		return Summary{}, fmt.Errorf("count the decisions of studio %d: %w", row.ID, err)
	}
	return Summary{Studio: row, State: studio.StateOf(own), Running: len(own), UnreadDecision: unread}, nil
}

// SessionView is a session with the last event written for it, nil when it has none.
type SessionView struct {
	studio.Session
	LastEvent *studio.Event
}

// ReportView is a report event with its fields; Report is nil when the stored text cannot be read.
type ReportView struct {
	Event  studio.Event
	Report *studio.Report
}

// Detail is a studio with the sessions of its latest assignment, window first, and its reports, newest first.
type Detail struct {
	Summary
	Sessions []SessionView
	Reports  []ReportView
}

// GetStudio reads one studio.
type GetStudio struct {
	repo studio.Repository
}

// NewGetStudio creates the use case on repo.
func NewGetStudio(repo studio.Repository) *GetStudio { return &GetStudio{repo: repo} }

// Handle returns the studio; studio.ErrNotFound when there is none.
func (query *GetStudio) Handle(ctx context.Context, id int64) (Detail, error) {
	row, err := query.repo.Studio(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	sessions, err := query.repo.Sessions(ctx, id)
	if err != nil {
		return Detail{}, fmt.Errorf("list the sessions of studio %d: %w", id, err)
	}
	var running []studio.Session
	for _, session := range sessions {
		if session.Running() {
			running = append(running, session)
		}
	}
	summary, err := summarize(ctx, query.repo, row, running)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{Summary: summary}
	for _, session := range latestAssignment(sessions) {
		events, err := query.repo.Events(ctx, session.ID)
		if err != nil {
			return Detail{}, fmt.Errorf("list the events of studio session %d: %w", session.ID, err)
		}
		view := SessionView{Session: session}
		if len(events) > 0 {
			view.LastEvent = &events[len(events)-1]
		}
		detail.Sessions = append(detail.Sessions, view)
	}
	reports, err := query.repo.Reports(ctx, id, ReportLimit)
	if err != nil {
		return Detail{}, fmt.Errorf("list the reports of studio %d: %w", id, err)
	}
	for _, event := range reports {
		view := ReportView{Event: event}
		if event.ReportJSON != nil {
			if parsed, ok := studio.ParseReport(*event.ReportJSON); ok {
				view.Report = &parsed
			}
		}
		detail.Reports = append(detail.Reports, view)
	}
	return detail, nil
}

// latestAssignment is the newest window of sessions, then its workers, oldest first.
func latestAssignment(sessions []studio.Session) []studio.Session {
	var window *studio.Session
	for position := len(sessions) - 1; position >= 0; position-- {
		if sessions[position].Role == studio.RoleWindow {
			window = &sessions[position]
			break
		}
	}
	if window == nil {
		return nil
	}
	chosen := []studio.Session{*window}
	for _, session := range sessions {
		if session.ParentID != nil && *session.ParentID == window.ID {
			chosen = append(chosen, session)
		}
	}
	return chosen
}
