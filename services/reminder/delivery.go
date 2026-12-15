// Package reminder is the shared delivery of the system reminders: it says whether the reminder hours are open, keeps
// the plain notices that come outside them, and records which subjects each source reminded.
package reminder

import (
	"context"
	"log/slog"
	"sync"
	"time"

	domain "telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"

	"pkg/taipei"
)

// Delivery is the shared delivery. A nil *Delivery is always open, holds nothing and records nothing.
type Delivery struct {
	Store domain.Store

	pruneMutex sync.Mutex
	prunedOn   string
}

// NewDelivery creates the delivery on store.
func NewDelivery(store domain.Store) *Delivery { return &Delivery{Store: store} }

// Open reports whether now is inside the reminder hours of config; a nil delivery is always open.
func (delivery *Delivery) Open(config settingsdomain.Config, now time.Time) bool {
	return delivery == nil || domain.Open(config, now)
}

// Record stores that source reminded subjects at now; a failure is only logged. It deletes the records older than
// RetentionDays at the first record of each Taiwan day.
func (delivery *Delivery) Record(ctx context.Context, source domain.Source, subjects []string, now time.Time) {
	if delivery == nil || len(subjects) == 0 {
		return
	}
	delivery.pruneOncePerDay(ctx, now)
	if err := delivery.Store.Record(ctx, source, subjects, now); err != nil {
		slog.WarnContext(ctx, "could not record the subjects of a reminder", "source", source, "error", err)
	}
}

// RecentFromOthers is the subjects a source other than source reminded less than RepeatWithin before now; none when the
// records cannot be read, which is logged.
func (delivery *Delivery) RecentFromOthers(ctx context.Context, source domain.Source, now time.Time) map[string]bool {
	if delivery == nil {
		return nil
	}
	notices, err := delivery.Store.Notices(ctx, now.Add(-domain.RepeatWithin))
	if err != nil {
		slog.WarnContext(ctx, "could not read the reminder records", "error", err)
		return nil
	}
	return domain.RecentFromOthers(notices, source, now)
}

// Hold keeps a plain notice of source to send when the reminder hours open.
func (delivery *Delivery) Hold(ctx context.Context, source domain.Source, subjects []string, text string, pause bool, now time.Time) error {
	if delivery == nil {
		return nil
	}
	return delivery.Store.Hold(ctx, domain.Held{Source: source, Subjects: subjects, Text: text, Pause: pause, HeldAt: now})
}

// Release sends the held notices in as few messages of at most limit characters as they fit, oldest first, through
// send; each message that was sent deletes its notices and records their subjects. It stops at the first message that
// cannot be sent, which waits for the next call.
func (delivery *Delivery) Release(ctx context.Context, limit int, now time.Time, send func(ctx context.Context, text string, pause bool) error) error {
	if delivery == nil {
		return nil
	}
	held, err := delivery.Store.Held(ctx)
	if err != nil || len(held) == 0 {
		return err
	}
	byID := make(map[int64]domain.Held, len(held))
	for _, notice := range held {
		byID[notice.ID] = notice
	}
	for _, message := range domain.Combine(held, limit) {
		if err := send(ctx, message.Text, message.Pause); err != nil {
			return err
		}
		if err := delivery.Store.Release(ctx, message.IDs); err != nil {
			return err
		}
		for _, id := range message.IDs {
			delivery.Record(ctx, byID[id].Source, byID[id].Subjects, now)
		}
	}
	return nil
}

func (delivery *Delivery) pruneOncePerDay(ctx context.Context, now time.Time) {
	today := taipei.In(now).Format("2006-01-02")
	delivery.pruneMutex.Lock()
	defer delivery.pruneMutex.Unlock()
	if delivery.prunedOn == today {
		return
	}
	if err := delivery.Store.Prune(ctx, now.AddDate(0, 0, -domain.RetentionDays)); err != nil {
		slog.WarnContext(ctx, "could not prune the reminder records", "error", err)
		return
	}
	delivery.prunedOn = today
}
