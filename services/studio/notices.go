package studio

import (
	"context"
	"errors"
	"fmt"
	"time"

	"telebrain/domain/studio"
)

// Notices are the events the coordinator has not been told of, for the brain to read and mark.
type Notices struct {
	repo studio.Repository
	now  func() time.Time
}

// NewNotices creates the notices of repo.
func NewNotices(repo studio.Repository) *Notices { return &Notices{repo: repo, now: time.Now} }

// Pending are the undelivered notices, oldest first, with the name of their studios.
func (notices *Notices) Pending(ctx context.Context) ([]studio.Notice, error) {
	events, err := notices.repo.Undelivered(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the pending studio notices: %w", err)
	}
	names := map[int64]string{}
	pending := make([]studio.Notice, 0, len(events))
	for _, event := range events {
		name, known := names[event.StudioID]
		if !known {
			row, err := notices.repo.Studio(ctx, event.StudioID)
			if err != nil {
				return nil, fmt.Errorf("read the studio of notice %d: %w", event.ID, err)
			}
			name = row.Name
			names[event.StudioID] = name
		}
		notice := studio.Notice{Event: event, StudioName: name}
		if event.TaskID != nil {
			task, err := notices.repo.Task(ctx, *event.TaskID)
			switch {
			case err == nil:
				notice.TaskTitle = task.Title
			case !errors.Is(err, studio.ErrNotFound):
				return nil, fmt.Errorf("read the task of notice %d: %w", event.ID, err)
			}
		}
		pending = append(pending, notice)
	}
	return pending, nil
}

// Mark records that the coordinator was told of the event; false when it was already.
func (notices *Notices) Mark(ctx context.Context, eventID int64) (bool, error) {
	return notices.repo.MarkDelivered(ctx, eventID, notices.now())
}
