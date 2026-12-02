// Package query holds the todo sync read use cases: the connector list, the calls to a connector's server that never
// write, the settings and the sync status.
package query

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"telebrain/application/todosync/dto"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"

	"pkg/taipei"
)

// UpstreamError is a failure of the external server; its message never carries the token.
type UpstreamError struct{ Message string }

// Error implements error.
func (err *UpstreamError) Error() string { return err.Message }

func upstream(err error, token string) error {
	return &UpstreamError{Message: todosync.ScrubSecret(err.Error(), token)}
}

// ConnectorView is a stored connector with the cached options of its parameters by parameter name; a parameter that was
// never fetched has no entry.
type ConnectorView struct {
	todosync.Connector
	Options map[string]todosync.ParamOptions
}

// ListConnectors lists the connectors with the cached options of their parameters.
type ListConnectors struct {
	store   todosync.ConnectorStore
	options todosync.OptionStore
}

// NewListConnectors creates the query.
func NewListConnectors(store todosync.ConnectorStore, options todosync.OptionStore) *ListConnectors {
	return &ListConnectors{store: store, options: options}
}

// Handle returns the connectors in id order; the options of all of them are read in one query.
func (query *ListConnectors) Handle(ctx context.Context) ([]ConnectorView, error) {
	connectors, err := query.store.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(connectors))
	for _, connector := range connectors {
		if todosync.HasOptionsSource(connector.Params) {
			ids = append(ids, connector.ID)
		}
	}
	cached, err := query.options.OptionsByConnectors(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read the cached options: %w", err)
	}
	views := make([]ConnectorView, 0, len(connectors))
	for _, connector := range connectors {
		views = append(views, ConnectorView{Connector: connector, Options: cached[connector.ID]})
	}
	return views, nil
}

// ListConnectorTools lists the tools of the server of a stored connector.
type ListConnectorTools struct {
	store  todosync.ConnectorStore
	remote todosync.Remote
}

// NewListConnectorTools creates the query.
func NewListConnectorTools(store todosync.ConnectorStore, remote todosync.Remote) *ListConnectorTools {
	return &ListConnectorTools{store: store, remote: remote}
}

// Handle returns the tools, or todosync.ErrNotFound, or an *UpstreamError.
func (query *ListConnectorTools) Handle(ctx context.Context, id int64) ([]todosync.RemoteTool, error) {
	connector, err := query.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	tools, err := query.remote.ListTools(ctx, connector.URL, connector.Token)
	if err != nil {
		return nil, upstream(err, connector.Token)
	}
	return tools, nil
}

// ProbeTools lists the tools of a server that is not saved as a connector yet.
type ProbeTools struct {
	store  todosync.ConnectorStore
	remote todosync.Remote
}

// NewProbeTools creates the query.
func NewProbeTools(store todosync.ConnectorStore, remote todosync.Remote) *ProbeTools {
	return &ProbeTools{store: store, remote: remote}
}

// Probe is the server to list the tools of: the token entered, and the connector being edited whose stored token may
// be used.
type Probe struct {
	URL   string
	Token *string
	ID    *int64
}

// Handle checks the URL, then uses the token entered; without one it uses the stored token of connector ID only when
// that connector has the same URL, and otherwise sends no token. A URL that is not http or https is a
// *todosync.InvalidError, an ID that names no connector todosync.ErrNotFound, a failing server an *UpstreamError.
func (query *ProbeTools) Handle(ctx context.Context, probe Probe) ([]todosync.RemoteTool, error) {
	url, token, err := probe.credentials(ctx, query.store)
	if err != nil {
		return nil, err
	}
	tools, err := query.remote.ListTools(ctx, url, token)
	if err != nil {
		return nil, upstream(err, token)
	}
	return tools, nil
}

// Call calls tool with args on the server of probe, with the credentials Handle uses. A failing server is an
// *UpstreamError; a tool that answers with an error result is not an error of the call.
func (query *ProbeTools) Call(ctx context.Context, probe Probe, tool string, args map[string]any) (todosync.ToolResult, error) {
	url, token, err := probe.credentials(ctx, query.store)
	if err != nil {
		return todosync.ToolResult{}, err
	}
	result, err := query.remote.CallTool(ctx, url, token, tool, args)
	if err != nil {
		return todosync.ToolResult{}, upstream(err, token)
	}
	return result, nil
}

// credentials checks the URL and chooses the token by the rule of Handle of ProbeTools.
func (probe Probe) credentials(ctx context.Context, store todosync.ConnectorStore) (url, token string, err error) {
	url = strings.TrimSpace(probe.URL)
	if !todosync.ValidMCPURL(url) {
		return "", "", &todosync.InvalidError{Message: "MCP 網址必須是 http 或 https"}
	}
	if probe.ID != nil {
		stored, err := store.Get(ctx, *probe.ID)
		if err != nil {
			return "", "", err
		}
		if stored.URL == url {
			token = stored.Token
		}
	}
	if probe.Token != nil && *probe.Token != "" {
		token = *probe.Token
	}
	return url, token, nil
}

// OptionsPreview is the choices an options source gives: Options is empty and Error is set, without the token, when the
// fetch failed.
type OptionsPreview struct {
	Options []todosync.Option
	Error   string
}

// PreviewOptions fetches the choices of an options source that is not saved yet; it never writes.
type PreviewOptions struct {
	store  todosync.ConnectorStore
	remote todosync.Remote
}

// NewPreviewOptions creates the query.
func NewPreviewOptions(store todosync.ConnectorStore, remote todosync.Remote) *PreviewOptions {
	return &PreviewOptions{store: store, remote: remote}
}

// Handle reads the options of source, a parameter's options_source as decoded from JSON, from the server of probe with
// the token chosen as ProbeTools does. A URL or source that is not valid is a *todosync.InvalidError, an ID that names
// no connector todosync.ErrNotFound; a failing server is not an error but OptionsPreview.Error.
func (query *PreviewOptions) Handle(ctx context.Context, probe Probe, source any) (OptionsPreview, error) {
	url, token, err := probe.credentials(ctx, query.store)
	if err != nil {
		return OptionsPreview{}, err
	}
	normalized, err := todosync.NormalizeOptionsSource(source)
	if err != nil {
		return OptionsPreview{}, asInvalid(err)
	}
	if normalized == nil {
		return OptionsPreview{}, &todosync.InvalidError{Message: "缺少選項來源"}
	}
	options, err := todosync.FetchOptions(ctx, query.remote, url, token, *normalized)
	if err != nil {
		attrs := []any{"tool", normalized.Tool, "error", todosync.OptionsLogText(err, token)}
		if probe.ID != nil {
			attrs = append(attrs, "connector_id", *probe.ID)
		}
		slog.WarnContext(ctx, "previewing the options of a connector parameter failed", attrs...)
		return OptionsPreview{Options: []todosync.Option{}, Error: todosync.OptionsErrorText(err, token)}, nil
	}
	return OptionsPreview{Options: options}, nil
}

// Preview is the arguments a connector would send.
type Preview struct {
	CreateArgs map[string]any
	// UpdateArgs is nil when the connector has no update tool.
	UpdateArgs map[string]any
}

// PreviewConnector renders the templates of a connector for a todo or a sample; it never contacts the server.
type PreviewConnector struct {
	store todosync.ConnectorStore
	todos todo.Repository
}

// NewPreviewConnector creates the query.
func NewPreviewConnector(store todosync.ConnectorStore, todos todo.Repository) *PreviewConnector {
	return &PreviewConnector{store: store, todos: todos}
}

// Handle renders for the todo, or for a sample when todoID is nil. A missing connector is todosync.ErrNotFound, a
// missing todo todo.ErrNotFound and a template that cannot be rendered a *todosync.InvalidError.
func (query *PreviewConnector) Handle(ctx context.Context, id int64, todoID *int64) (Preview, error) {
	connector, err := query.store.Get(ctx, id)
	if err != nil {
		return Preview{}, err
	}
	fields := todosync.SampleFields()
	if todoID != nil {
		row, err := query.todos.Get(ctx, *todoID)
		if err != nil {
			return Preview{}, err
		}
		fields = previewFields(row)
	}
	created, err := todosync.Render(connector.CreateArgs, fields, connector.Statuses, todosync.Create)
	if err != nil {
		return Preview{}, asInvalid(err)
	}
	preview := Preview{CreateArgs: created}
	if connector.UpdateTool != nil && connector.UpdateArgs != nil {
		updated, err := todosync.Render(connector.UpdateArgs, fields, connector.Statuses, todosync.Update)
		if err != nil {
			return Preview{}, asInvalid(err)
		}
		preview.UpdateArgs = updated
	}
	return preview, nil
}

func asInvalid(err error) error {
	var invalid *todosync.InvalidError
	if errors.As(err, &invalid) {
		return invalid
	}
	return &todosync.InvalidError{Message: err.Error()}
}

func previewFields(row todo.Todo) todosync.Fields {
	whenText := func(when *todo.When) string {
		if when == nil {
			return ""
		}
		return when.String()
	}
	due, start := whenText(row.DueAt), whenText(row.StartAt)
	dueDate, dueTime := todosync.SplitWhen(due)
	startDate, startTime := todosync.SplitWhen(start)
	fields := todosync.Fields{
		Title: row.DisplayTitle(), Content: row.Content, Status: row.Status, DueAt: due, DueDate: dueDate, DueTime: dueTime,
		StartAt: start, StartDate: startDate, StartTime: startTime, TodoID: &row.ID,
	}
	if row.TypeName != nil {
		fields.Type = *row.TypeName
	}
	return fields
}

// PushOutcome is how a test push ended.
type PushOutcome int

// Push outcomes.
const (
	// PushRead is a call that returned an external id.
	PushRead PushOutcome = iota
	// PushUnreadable is a call that succeeded but returned no readable external id.
	PushUnreadable
	// PushToolError is a call the tool reported as failed.
	PushToolError
	// PushUnreachable is a call that did not reach the tool.
	PushUnreachable
)

// PushResult is what the test push did.
type PushResult struct {
	Outcome   PushOutcome
	Arguments map[string]any
	// Result is the result text, at most 500 characters.
	Result     string
	ExternalID string
	// Error is the message of every outcome but PushRead, without the token.
	Error string
}

// TestPush calls the create tool of a connector once with a sample todo.
type TestPush struct {
	store  todosync.ConnectorStore
	remote todosync.Remote
}

// NewTestPush creates the query.
func NewTestPush(store todosync.ConnectorStore, remote todosync.Remote) *TestPush {
	return &TestPush{store: store, remote: remote}
}

// Handle renders the create arguments for the sample todo titled "telebrain 連線測試", calls the create tool and
// reads the external id. The sample's value of each parameter is the non-blank value in params, else the connector's
// default, else blank; names in params that the connector does not define are ignored. A missing connector is
// todosync.ErrNotFound; a template that cannot be rendered, or a required parameter that is still blank (named by its
// label, before any call), is a *todosync.InvalidError.
func (query *TestPush) Handle(ctx context.Context, id int64, params map[string]string) (PushResult, error) {
	connector, err := query.store.Get(ctx, id)
	if err != nil {
		return PushResult{}, err
	}
	fields := todosync.ConnectionTestFields()
	fields.Params = make(map[string]string, len(connector.Params))
	for _, param := range connector.Params {
		var own *string
		if value, found := params[param.Name]; found {
			own = &value
		}
		fields.Params[param.Name] = todosync.ResolveParam(own, param.Default)
	}
	if labels := todosync.MissingRequiredLabels(connector.Params, fields.Params); len(labels) > 0 {
		return PushResult{}, &todosync.InvalidError{Message: "缺少必填參數：" + strings.Join(labels, todosync.MissingParamsSeparator)}
	}
	arguments, err := todosync.Render(connector.CreateArgs, fields, connector.Statuses, todosync.Create)
	if err != nil {
		return PushResult{}, asInvalid(err)
	}
	called, err := query.remote.CallTool(ctx, connector.URL, connector.Token, connector.CreateTool, arguments)
	if err != nil {
		return PushResult{Outcome: PushUnreachable, Arguments: arguments, Error: todosync.ScrubSecret(err.Error(), connector.Token)}, nil
	}
	if called.IsError {
		message := called.Text
		if message == "" {
			message = "外部工具回報錯誤"
		}
		return PushResult{Outcome: PushToolError, Arguments: arguments, Result: called.Text, Error: todosync.ScrubSecret(message, connector.Token)}, nil
	}
	externalID, err := todosync.ExtractExternalID(called.Structured, called.Text, connector.IDPath)
	if err != nil {
		result := PushResult{Outcome: PushUnreadable, Arguments: arguments, Error: todosync.ScrubSecret(err.Error(), connector.Token)}
		var unreadable *todosync.ExtractError
		if errors.As(err, &unreadable) {
			result.Result = unreadable.Raw
		}
		return result, nil
	}
	return PushResult{Outcome: PushRead, Arguments: arguments, Result: called.Text, ExternalID: externalID}, nil
}

// GetSettings reads the sync settings.
type GetSettings struct{ store todosync.SettingsStore }

// NewGetSettings creates the query.
func NewGetSettings(store todosync.SettingsStore) *GetSettings { return &GetSettings{store: store} }

// Handle returns the settings.
func (query *GetSettings) Handle(ctx context.Context) (todosync.Settings, error) {
	return query.store.Settings(ctx)
}

// RunState tells whether a sync run is in progress.
type RunState interface{ IsRunning() bool }

// statusTimeLayout is how the status shows a time.
const statusTimeLayout = "2006-01-02 15:04"

// GetStatus reads the state of the sync: whether a run is in progress and, per connector, the last run.
type GetStatus struct {
	connectors todosync.ConnectorStore
	links      todosync.LinkStore
	state      RunState
}

// NewGetStatus creates the query.
func NewGetStatus(connectors todosync.ConnectorStore, links todosync.LinkStore, state RunState) *GetStatus {
	return &GetStatus{connectors: connectors, links: links, state: state}
}

// Handle returns the status; times are shown as YYYY-MM-DD HH:MM in Taiwan time.
func (query *GetStatus) Handle(ctx context.Context) (dto.Status, error) {
	location := taipei.Location
	connectors, err := query.connectors.List(ctx)
	if err != nil {
		return dto.Status{}, err
	}
	runs, err := query.links.Runs(ctx)
	if err != nil {
		return dto.Status{}, err
	}
	pending, err := query.links.Pending(ctx)
	if err != nil {
		return dto.Status{}, fmt.Errorf("read the pending links: %w", err)
	}
	held, err := query.links.HeldMessages(ctx)
	if err != nil {
		return dto.Status{}, err
	}
	status := dto.Status{Running: query.state.IsRunning(), Connectors: make([]dto.ConnectorStatus, 0, len(connectors))}
	for _, connector := range connectors {
		entry := dto.ConnectorStatus{ID: connector.ID, Name: connector.Name, Pending: pending[connector.ID]}
		entry.MissingTodos, entry.MissingParams = countMissing(held[connector.ID])
		if run, found := runs[connector.ID]; found {
			entry.StartedAt, entry.EndedAt = formatTime(run.StartedAt, location), formatTime(run.EndedAt, location)
			entry.Successes, entry.Failures, entry.LastError = run.Successes, run.Failures, run.LastError
		}
		status.Connectors = append(status.Connectors, entry)
	}
	return status, nil
}

// countMissing counts the hold messages, one per todo, and the todos per parameter label.
func countMissing(messages []string) (int64, []dto.MissingParam) {
	var total int64
	var params []dto.MissingParam
	index := map[string]int{}
	for _, message := range messages {
		labels := todosync.MissingParamLabels(message)
		if len(labels) == 0 {
			continue
		}
		total++
		for _, label := range labels {
			position, seen := index[label]
			if !seen {
				position = len(params)
				index[label] = position
				params = append(params, dto.MissingParam{Label: label})
			}
			params[position].Todos++
		}
	}
	return total, params
}

func formatTime(moment time.Time, location *time.Location) *string {
	if moment.IsZero() {
		return nil
	}
	text := moment.In(location).Format(statusTimeLayout)
	return &text
}
