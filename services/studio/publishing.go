package studio

import (
	"context"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/studio"
)

// PublishingRepository is a studio.Repository that announces event.TopicStudios after each write that changed the
// studios, sessions or events the console shows.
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

// CreateStudio implements studio.Repository.
func (repo *PublishingRepository) CreateStudio(ctx context.Context, draft studio.Draft, now time.Time) (studio.Studio, error) {
	created, err := repo.Repository.CreateStudio(ctx, draft, now)
	if err == nil {
		repo.publish()
	}
	return created, err
}

// UpdateStudio implements studio.Repository.
func (repo *PublishingRepository) UpdateStudio(ctx context.Context, id int64, edit studio.Edit, now time.Time) (studio.Studio, error) {
	updated, err := repo.Repository.UpdateStudio(ctx, id, edit, now)
	if err == nil {
		repo.publish()
	}
	return updated, err
}

// OpenSession implements studio.Repository.
func (repo *PublishingRepository) OpenSession(ctx context.Context, session studio.NewSession, limits studio.Limits, now time.Time) (studio.Session, error) {
	opened, err := repo.Repository.OpenSession(ctx, session, limits, now)
	if err == nil {
		repo.publish()
	}
	return opened, err
}

// SetStatus implements studio.Repository.
func (repo *PublishingRepository) SetStatus(ctx context.Context, id int64, status studio.SessionStatus, now time.Time) (bool, error) {
	changed, err := repo.Repository.SetStatus(ctx, id, status, now)
	if err == nil && changed {
		repo.publish()
	}
	return changed, err
}

// EndSession implements studio.Repository.
func (repo *PublishingRepository) EndSession(ctx context.Context, id int64, status studio.SessionStatus, last *studio.Event, now time.Time) (bool, error) {
	changed, err := repo.Repository.EndSession(ctx, id, status, last, now)
	if err == nil && changed {
		repo.publish()
	}
	return changed, err
}

// AppendEvent implements studio.Repository.
func (repo *PublishingRepository) AppendEvent(ctx context.Context, row studio.Event) (studio.Event, error) {
	stored, err := repo.Repository.AppendEvent(ctx, row)
	if err == nil {
		repo.publish()
	}
	return stored, err
}

// MarkRead implements studio.Repository.
func (repo *PublishingRepository) MarkRead(ctx context.Context, eventID int64, now time.Time) (bool, error) {
	changed, err := repo.Repository.MarkRead(ctx, eventID, now)
	if err == nil && changed {
		repo.publish()
	}
	return changed, err
}

// InterruptRunning implements studio.Repository.
func (repo *PublishingRepository) InterruptRunning(ctx context.Context, now time.Time) (int, error) {
	interrupted, err := repo.Repository.InterruptRunning(ctx, now)
	if err == nil && interrupted > 0 {
		repo.publish()
	}
	return interrupted, err
}

// Prune implements studio.Repository.
func (repo *PublishingRepository) Prune(ctx context.Context, before time.Time) (events, sessions int64, err error) {
	events, sessions, err = repo.Repository.Prune(ctx, before)
	if err == nil && sessions > 0 {
		repo.publish()
	}
	return events, sessions, err
}
