package todosync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"telebrain/domain/todosync"
)

// maxFetchPasses bounds how often one refresh starts over because the connector changed while it was fetching.
const maxFetchPasses = 3

// OptionsFetcher fetches the choices of connector parameters from the connector's own server and stores them. Calls for
// one connector that overlap share one fetch; no external call runs inside a database transaction.
type OptionsFetcher struct {
	connectors todosync.ConnectorStore
	store      todosync.OptionStore
	remote     todosync.Remote
	now        func() time.Time

	mutex   sync.Mutex
	flights map[int64]*flight
	async   sync.WaitGroup
}

// flight is the fetch of one connector in progress; waiters counts the calls that joined it.
type flight struct {
	done    chan struct{}
	err     error
	waiters int
}

var _ todosync.OptionsRefresher = (*OptionsFetcher)(nil)

// NewOptionsFetcher creates the fetcher; now is time.Now in production.
func NewOptionsFetcher(connectors todosync.ConnectorStore, store todosync.OptionStore, remote todosync.Remote, now func() time.Time) *OptionsFetcher {
	if now == nil {
		now = time.Now
	}
	return &OptionsFetcher{connectors: connectors, store: store, remote: remote, now: now, flights: map[int64]*flight{}}
}

// RefreshAsync implements todosync.OptionsRefresher.
func (fetcher *OptionsFetcher) RefreshAsync(connectorID int64) {
	fetcher.async.Add(1)
	go func() {
		defer fetcher.async.Done()
		ctx := context.Background()
		if err := fetcher.Refresh(ctx, connectorID); err != nil && !errors.Is(err, todosync.ErrNotFound) {
			slog.ErrorContext(ctx, "fetching the parameter options did not finish", "connector_id", connectorID, "error", err)
		}
	}()
}

// Wait returns when every fetch started by RefreshAsync has ended.
func (fetcher *OptionsFetcher) Wait() { fetcher.async.Wait() }

// Refresh implements todosync.OptionsRefresher; a call that overlaps a fetch of the same connector waits for it and
// returns its result.
func (fetcher *OptionsFetcher) Refresh(ctx context.Context, connectorID int64) error {
	fetcher.mutex.Lock()
	if running, found := fetcher.flights[connectorID]; found {
		running.waiters++
		fetcher.mutex.Unlock()
		select {
		case <-running.done:
			return running.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	current := &flight{done: make(chan struct{})}
	fetcher.flights[connectorID] = current
	fetcher.mutex.Unlock()

	// the fetch belongs to the connector, not to the caller that happened to start it
	current.err = fetcher.fetchConnector(context.WithoutCancel(ctx), connectorID)

	fetcher.mutex.Lock()
	delete(fetcher.flights, connectorID)
	fetcher.mutex.Unlock()
	close(current.done)
	return current.err
}

// RefreshAll fetches the options of every connector that has a parameter with an options source, one after another; a
// cancelled ctx stops before the next connector.
func (fetcher *OptionsFetcher) RefreshAll(ctx context.Context) {
	connectors, err := fetcher.connectors.List(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "listing the connectors to fetch parameter options failed", "error", err)
		return
	}
	for _, connector := range connectors {
		if ctx.Err() != nil {
			return
		}
		if !todosync.HasOptionsSource(connector.Params) {
			continue
		}
		if err := fetcher.Refresh(ctx, connector.ID); err != nil {
			slog.ErrorContext(ctx, "fetching the parameter options did not finish", "connector_id", connector.ID, "error", err)
		}
	}
}

// fetchConnector fetches every parameter that has an options source and starts over, at most maxFetchPasses times in
// all, when a result was dropped because the connector changed meanwhile.
func (fetcher *OptionsFetcher) fetchConnector(ctx context.Context, connectorID int64) error {
	for range maxFetchPasses {
		connector, err := fetcher.connectors.Get(ctx, connectorID)
		if err != nil {
			return err
		}
		changed := false
		for _, param := range connector.Params {
			if param.OptionsSource == nil {
				continue
			}
			switch err := fetcher.fetchParam(ctx, connector, param); {
			case err == nil:
			case errors.Is(err, todosync.ErrOptionsStale):
				changed = true
			case errors.Is(err, todosync.ErrOptionsGone):
				// the connector or the parameter was deleted while fetching; there is nothing to store
			default:
				return err
			}
		}
		if !changed {
			return nil
		}
	}
	return nil
}

// fetchParam calls the tool of the options source and stores the options, or the failure. The error is that of the
// store: ErrOptionsStale or ErrOptionsGone when the result was dropped.
func (fetcher *OptionsFetcher) fetchParam(ctx context.Context, connector todosync.Connector, param todosync.Param) error {
	source := *param.OptionsSource
	hash := todosync.SourceHash(source)
	options, fetchErr := fetcher.fetch(ctx, connector, source)
	at := fetcher.now()
	if fetchErr != nil {
		message := todosync.TruncateChars(todosync.ScrubSecret(fetchErr.Error(), connector.Token), errorTextLimit)
		return fetcher.store.RecordFetchError(ctx, connector.ID, param.Name, hash, message, at)
	}
	return fetcher.store.ReplaceOptions(ctx, connector.ID, param.Name, hash, options, at)
}

func (fetcher *OptionsFetcher) fetch(ctx context.Context, connector todosync.Connector, source todosync.OptionsSource) ([]todosync.Option, error) {
	result, err := fetcher.remote.CallTool(ctx, connector.URL, connector.Token, source.Tool, source.Args)
	if err != nil {
		return nil, err
	}
	if result.IsError {
		return nil, fmt.Errorf("外部工具回傳錯誤：%s", result.Text)
	}
	return todosync.ParseOptions(source, result)
}
