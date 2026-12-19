package conversation

import (
	"context"
	"log/slog"
	"time"

	"telebrain/domain/homemessage"
	"telebrain/services/brain"
	studioservice "telebrain/services/studio"
)

// HomeMessageStore keeps the owner's messages of the main conversation and deletes the old ones;
// *repository.HomeMessageRepository implements it.
type HomeMessageStore interface {
	brain.HomeMessages
	Prune(ctx context.Context, before time.Time) (int64, error)
}

// startHomePrune deletes the owner messages of the main conversation sent more than homemessage.RetentionDays ago,
// studioservice.FirstPrune after the start and every studioservice.PruneInterval after that, whether a studio runs or
// not; the returned function stops it.
func (service *Service) startHomePrune(ctx context.Context) (stop func()) {
	store := service.studios.HomeMessages
	if store == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runHomePrune(ctx, store, time.Now, time.After)
	}()
	return func() {
		cancel()
		<-done
	}
}

// runHomePrune prunes after each wait until ctx ends; a failure is a Warn line and the next prune tries again.
func runHomePrune(ctx context.Context, store HomeMessageStore, now func() time.Time, wait func(time.Duration) <-chan time.Time) {
	delay := studioservice.FirstPrune
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait(delay):
		}
		pruned, err := store.Prune(ctx, now().AddDate(0, 0, -homemessage.RetentionDays))
		if err != nil {
			slog.WarnContext(ctx, "main-conversation messages not pruned", "error", err)
		} else {
			slog.InfoContext(ctx, "main-conversation messages pruned", "messages", pruned)
		}
		delay = studioservice.PruneInterval
	}
}
