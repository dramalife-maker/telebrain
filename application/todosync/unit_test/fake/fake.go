// Package fake holds in-memory test doubles for the todo sync application layer.
package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"telebrain/domain/todosync"
)

// Connectors is an in-memory todosync.ConnectorStore and todosync.SettingsStore.
type Connectors struct {
	mutex    sync.Mutex
	rows     map[int64]todosync.Connector
	lastID   int64
	settings todosync.Settings
	// SaveSettingsError makes SaveSettings fail with this error when set.
	SaveSettingsError error
}

var (
	_ todosync.ConnectorStore = (*Connectors)(nil)
	_ todosync.SettingsStore  = (*Connectors)(nil)
)

// NewConnectors creates an empty store whose interval is the default.
func NewConnectors() *Connectors {
	return &Connectors{rows: map[int64]todosync.Connector{}, settings: todosync.Settings{IntervalHours: todosync.DefaultIntervalHours}}
}

// List implements todosync.ConnectorStore.
func (store *Connectors) List(context.Context) ([]todosync.Connector, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	listed := make([]todosync.Connector, 0, len(store.rows))
	for _, row := range store.rows {
		listed = append(listed, row)
	}
	sort.Slice(listed, func(left, right int) bool { return listed[left].ID < listed[right].ID })
	return listed, nil
}

// Get implements todosync.ConnectorStore.
func (store *Connectors) Get(_ context.Context, id int64) (todosync.Connector, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	row, found := store.rows[id]
	if !found {
		return todosync.Connector{}, todosync.ErrNotFound
	}
	return row, nil
}

// Add implements todosync.ConnectorStore.
func (store *Connectors) Add(_ context.Context, connector todosync.Connector) (int64, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	for _, row := range store.rows {
		if row.Name == connector.Name {
			return 0, &todosync.InvalidError{Message: "已有同名的連接器"}
		}
	}
	store.lastID++
	connector.ID = store.lastID
	store.rows[connector.ID] = connector
	return connector.ID, nil
}

// Replace implements todosync.ConnectorStore.
func (store *Connectors) Replace(_ context.Context, id int64, connector todosync.Connector) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if _, found := store.rows[id]; !found {
		return todosync.ErrNotFound
	}
	connector.ID = id
	store.rows[id] = connector
	return nil
}

// Delete implements todosync.ConnectorStore.
func (store *Connectors) Delete(_ context.Context, id int64) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if _, found := store.rows[id]; !found {
		return todosync.ErrNotFound
	}
	delete(store.rows, id)
	if store.settings.DefaultConnectorID != nil && *store.settings.DefaultConnectorID == id {
		store.settings.DefaultConnectorID = nil
	}
	return nil
}

// Settings implements todosync.SettingsStore.
func (store *Connectors) Settings(context.Context) (todosync.Settings, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.settings, nil
}

// SaveSettings implements todosync.SettingsStore; a default connector that does not exist is refused.
func (store *Connectors) SaveSettings(_ context.Context, settings todosync.Settings) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if store.SaveSettingsError != nil {
		return store.SaveSettingsError
	}
	if settings.DefaultConnectorID != nil {
		if _, found := store.rows[*settings.DefaultConnectorID]; !found {
			return &todosync.InvalidError{Message: todosync.ErrNotFound.Error()}
		}
	}
	store.settings = settings
	return nil
}

// Options is an in-memory todosync.OptionStore with fixed contents.
type Options struct {
	mutex sync.Mutex
	// Rows are the cached options by connector id and parameter name.
	Rows map[int64]map[string]todosync.ParamOptions
	// Queries are the connector ids of each OptionsByConnectors call.
	Queries [][]int64
}

var _ todosync.OptionStore = (*Options)(nil)

// Set stores the state of a parameter.
func (store *Options) Set(connectorID int64, param string, state todosync.ParamOptions) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if store.Rows == nil {
		store.Rows = map[int64]map[string]todosync.ParamOptions{}
	}
	if store.Rows[connectorID] == nil {
		store.Rows[connectorID] = map[string]todosync.ParamOptions{}
	}
	store.Rows[connectorID][param] = state
}

// ReplaceOptions implements todosync.OptionStore.
func (store *Options) ReplaceOptions(_ context.Context, connectorID int64, param, _ string, options []todosync.Option, at time.Time) error {
	store.Set(connectorID, param, todosync.ParamOptions{Options: options, FetchedAt: &at})
	return nil
}

// RecordFetchError implements todosync.OptionStore.
func (store *Options) RecordFetchError(_ context.Context, connectorID int64, param, _, message string, _ time.Time) error {
	store.mutex.Lock()
	state := store.Rows[connectorID][param]
	store.mutex.Unlock()
	state.Error = &message
	store.Set(connectorID, param, state)
	return nil
}

// OptionsByConnectors implements todosync.OptionStore.
func (store *Options) OptionsByConnectors(_ context.Context, connectorIDs []int64) (map[int64]map[string]todosync.ParamOptions, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.Queries = append(store.Queries, append([]int64(nil), connectorIDs...))
	found := map[int64]map[string]todosync.ParamOptions{}
	for _, id := range connectorIDs {
		if row, has := store.Rows[id]; has {
			found[id] = row
		}
	}
	return found, nil
}

// Refresher is a todosync.OptionsRefresher that records the connectors it was asked to refresh.
type Refresher struct {
	mutex sync.Mutex
	// Async and Sync are the connector ids of RefreshAsync and Refresh calls.
	Async, Sync []int64
	// Error is what Refresh returns.
	Error error
}

var _ todosync.OptionsRefresher = (*Refresher)(nil)

// RefreshAsync implements todosync.OptionsRefresher.
func (refresher *Refresher) RefreshAsync(connectorID int64) {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()
	refresher.Async = append(refresher.Async, connectorID)
}

// Refresh implements todosync.OptionsRefresher.
func (refresher *Refresher) Refresh(_ context.Context, connectorID int64) error {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()
	refresher.Sync = append(refresher.Sync, connectorID)
	return refresher.Error
}

// RemoteCall is one call a Remote received.
type RemoteCall struct {
	Method, URL, Token, Tool string
	Arguments                map[string]any
}

// Remote is a todosync.Remote that records its calls and answers from fixed values.
type Remote struct {
	mutex sync.Mutex
	calls []RemoteCall
	// Tools is what ListTools returns; ListError and CallError make the calls fail.
	Tools     []todosync.RemoteTool
	ListError error
	CallError error
	// Result is what CallTool returns.
	Result todosync.ToolResult
}

var _ todosync.Remote = (*Remote)(nil)

// ListTools implements todosync.Remote.
func (remote *Remote) ListTools(_ context.Context, url, token string) ([]todosync.RemoteTool, error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	remote.calls = append(remote.calls, RemoteCall{Method: "list", URL: url, Token: token})
	return remote.Tools, remote.ListError
}

// CallTool implements todosync.Remote.
func (remote *Remote) CallTool(_ context.Context, url, token, name string, arguments map[string]any) (todosync.ToolResult, error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	remote.calls = append(remote.calls, RemoteCall{Method: "call", URL: url, Token: token, Tool: name, Arguments: arguments})
	return remote.Result, remote.CallError
}

// Calls returns the calls in order.
func (remote *Remote) Calls() []RemoteCall {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	return append([]RemoteCall(nil), remote.calls...)
}

// Links is a todosync.LinkStore that only serves the status: the runs, the pending counts and the hold messages are fixed.
type Links struct {
	todosync.LinkStore
	RunRows      map[int64]todosync.Run
	PendingCount map[int64]int64
	Held         map[int64][]string
}

// Runs implements todosync.LinkStore.
func (links *Links) Runs(context.Context) (map[int64]todosync.Run, error) { return links.RunRows, nil }

// Pending implements todosync.LinkStore.
func (links *Links) Pending(context.Context) (map[int64]int64, error) {
	return links.PendingCount, nil
}

// HeldMessages implements todosync.LinkStore.
func (links *Links) HeldMessages(context.Context) (map[int64][]string, error) {
	return links.Held, nil
}

// At builds a time in the given offset in hours east of UTC.
func At(year int, month time.Month, day, hour, minute, offset int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.FixedZone("test", offset*3600))
}
