package events

import (
	"context"
	"time"

	"telebrain/domain/event"
)

// WatchInterval is how often a Watcher compares the state outside the database.
const WatchInterval = time.Second

// Source describes one piece of state that lives outside the database.
type Source struct {
	// Topic is published when the fingerprint differs from the previous one.
	Topic event.Topic
	// Fingerprint renders the current state as a comparable text; it must be cheap and must not block.
	Fingerprint func(ctx context.Context) string
}

// Watcher publishes the topics of the state outside the database (runtime status, brain information, log
// file) when it changed. It compares only while an event stream is open; the first comparison after the
// watcher was created publishes every topic, and a change made while no stream was open is published by the
// first comparison after a stream opens.
type Watcher struct {
	publisher event.Publisher
	isWatched func() bool
	sources   []Source

	// previous holds the last fingerprint per source; nil until the first comparison.
	previous []string
}

// NewWatcher creates a watcher; isWatched reports whether an event stream is open (Hub.HasSubscribers).
func NewWatcher(publisher event.Publisher, isWatched func() bool, sources ...Source) *Watcher {
	return &Watcher{publisher: publisher, isWatched: isWatched, sources: sources}
}

// Check compares every source once; it does nothing while no event stream is open.
func (watcher *Watcher) Check(ctx context.Context) {
	if !watcher.isWatched() {
		return
	}
	current := make([]string, len(watcher.sources))
	for index, source := range watcher.sources {
		current[index] = source.Fingerprint(ctx)
	}
	previous := watcher.previous
	watcher.previous = current
	for index, source := range watcher.sources {
		if previous == nil || current[index] != previous[index] {
			watcher.publisher.Publish(source.Topic)
		}
	}
}

// Run calls Check on every tick until ctx ends or ticks is closed; ticks is time.NewTicker(WatchInterval).C
// in production. Check calls are sequential.
func (watcher *Watcher) Run(ctx context.Context, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, isOpen := <-ticks:
			if !isOpen {
				return
			}
			watcher.Check(ctx)
		}
	}
}
