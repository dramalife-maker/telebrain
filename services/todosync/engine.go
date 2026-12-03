package todosync

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"
)

// errorTextLimit is how many characters of an error are stored.
const errorTextLimit = 500

// TypeLister lists the todo types with the connector each one routes to.
type TypeLister interface {
	List(ctx context.Context) ([]todo.Type, error)
}

// OptionsRefresher fetches the parameter options of every connector.
type OptionsRefresher interface {
	RefreshAll(ctx context.Context)
}

// Dependencies are the ports a sync run reads and writes through. Options is optional: when set, the sync loop fetches
// the parameter options of every connector before each sync run.
type Dependencies struct {
	Connectors todosync.ConnectorStore
	Settings   todosync.SettingsStore
	Types      TypeLister
	Links      todosync.LinkStore
	Remote     todosync.Remote
	Publisher  event.Publisher
	Options    OptionsRefresher
	// Switch is the feature switch the sync loop reads before each round; nil reads as turned off.
	Switch todosync.FeatureSwitch
}

// Engine pushes local todos to the connectors they route to. A failed call is recorded on the link and does not
// stop the other todos; no external call runs inside a database transaction.
type Engine struct {
	deps Dependencies
	now  func() time.Time
}

// NewEngine creates the engine; now is time.Now in production.
func NewEngine(deps Dependencies, now func() time.Time) *Engine {
	if now == nil {
		now = time.Now
	}
	return &Engine{deps: deps, now: now}
}

type counters struct {
	successes, failures int64
	lastError           *string
}

// run is the state of one sync run.
type run struct {
	connectors map[int64]todosync.Connector
	types      map[int64]*int64
	defaultID  *int64
	links      map[todosync.LinkKey]todosync.Link
	stats      map[int64]*counters
}

// RunOnce runs one sync pass over every todo that needs one. The caller makes sure only one pass runs at a time. A
// todo or connector deleted while the pass runs only costs a warning; a cancelled ctx stops the pass before the next
// todo, and the call in progress runs to its end.
func (engine *Engine) RunOnce(ctx context.Context) error {
	state, err := engine.load(ctx)
	if err != nil {
		return err
	}
	engine.deps.Publisher.Publish(event.TopicTodoSync)
	defer engine.deps.Publisher.Publish(event.TopicTodoSync)

	todos, err := engine.deps.Links.PendingTodos(ctx)
	if err != nil {
		return err
	}
	started := engine.now()
	for _, row := range todos {
		if ctx.Err() != nil {
			break
		}
		if err := engine.syncTodo(ctx, state, row); err != nil {
			return err
		}
	}
	ended := engine.now()
	for connectorID, count := range state.stats {
		err := engine.deps.Links.SaveRun(ctx, todosync.Run{
			ConnectorID: connectorID, StartedAt: started, EndedAt: ended, Successes: count.successes, Failures: count.failures, LastError: count.lastError,
		})
		if err := engine.tolerate(ctx, err, "save the sync run", 0, connectorID); err != nil {
			return err
		}
	}
	return nil
}

func (engine *Engine) load(ctx context.Context) (*run, error) {
	connectors, err := engine.deps.Connectors.List(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := engine.deps.Settings.Settings(ctx)
	if err != nil {
		return nil, err
	}
	types, err := engine.deps.Types.List(ctx)
	if err != nil {
		return nil, err
	}
	links, err := engine.deps.Links.Links(ctx)
	if err != nil {
		return nil, err
	}
	state := &run{
		connectors: make(map[int64]todosync.Connector, len(connectors)), types: make(map[int64]*int64, len(types)),
		defaultID: settings.DefaultConnectorID, links: links, stats: map[int64]*counters{},
	}
	for _, connector := range connectors {
		state.connectors[connector.ID] = connector
		if connector.Enabled {
			state.stats[connector.ID] = &counters{}
		}
	}
	for _, kind := range types {
		state.types[kind.ID] = kind.ConnectorID
	}
	return state, nil
}

// tolerate turns the loss of a todo or connector into a warning; any other error ends the pass.
func (engine *Engine) tolerate(ctx context.Context, err error, action string, todoID, connectorID int64) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, todosync.ErrReferenceGone):
		slog.WarnContext(ctx, "todo sync skipped a write because the todo or connector was deleted", "action", action, "todo_id", todoID, "connector_id", connectorID)
		return nil
	default:
		return err
	}
}

// target is the connector a todo is pushed to: that of its type, or the default one for a todo without a type.
func (state *run) target(row todo.Todo) *int64 {
	if row.TypeID != nil {
		return state.types[*row.TypeID]
	}
	return state.defaultID
}

func (state *run) activeConnector(todoID int64) (int64, bool) {
	for key, link := range state.links {
		if key.TodoID == todoID && link.Active {
			return key.ConnectorID, true
		}
	}
	return 0, false
}

func (engine *Engine) syncTodo(ctx context.Context, state *run, row todo.Todo) error {
	var target *todosync.Connector
	if id := state.target(row); id != nil {
		connector, found := state.connectors[*id]
		if found && !connector.Enabled {
			return nil
		}
		if found {
			target = &connector
		}
	}
	if active, found := state.activeConnector(row.ID); found && (target == nil || target.ID != active) {
		err := engine.deps.Links.Deactivate(ctx, row.ID, active)
		if err := engine.tolerate(ctx, err, "deactivate the link", row.ID, active); err != nil {
			return err
		}
		link := state.links[todosync.LinkKey{TodoID: row.ID, ConnectorID: active}]
		link.Active = false
		state.links[todosync.LinkKey{TodoID: row.ID, ConnectorID: active}] = link
	}
	if target == nil {
		return nil
	}
	linked := state.links[todosync.LinkKey{TodoID: row.ID, ConnectorID: target.ID}].Active
	switch {
	case !linked:
		return engine.createTodo(ctx, state, *target, row)
	case target.UpdateTool != nil:
		return engine.updateTodo(ctx, state, *target, row)
	default:
		return nil
	}
}

func whenText(when *todo.When) string {
	if when == nil {
		return ""
	}
	return when.String()
}

func fieldsOf(row todo.Todo) todosync.Fields {
	due, start := whenText(row.DueAt), whenText(row.StartAt)
	dueDate, dueTime := todosync.SplitWhen(due)
	startDate, startTime := todosync.SplitWhen(start)
	fields := todosync.Fields{
		Title: row.DisplayTitle(), Content: row.Content, Status: row.Status, DueAt: due, DueDate: dueDate, DueTime: dueTime,
		StartAt: start, StartDate: startDate, StartTime: startTime, TodoID: &row.ID, Params: map[string]string{},
	}
	if row.TypeName != nil {
		fields.Type = *row.TypeName
	}
	return fields
}

// todoParams are the string values of the params the todo stores; anything else is ignored.
func todoParams(raw *string) map[string]string {
	values := map[string]string{}
	if raw == nil {
		return values
	}
	var object map[string]any
	if json.Unmarshal([]byte(*raw), &object) != nil {
		return values
	}
	for key, value := range object {
		if text, isText := value.(string); isText {
			values[key] = text
		}
	}
	return values
}

// applyParams resolves each parameter of the connector: the todo's non-blank value, else the connector default.
func applyParams(fields *todosync.Fields, connector todosync.Connector, row todo.Todo) {
	stored := todoParams(row.Params)
	for _, param := range connector.Params {
		var own *string
		if value, found := stored[param.Name]; found {
			own = &value
		}
		fields.Params[param.Name] = todosync.ResolveParam(own, param.Default)
	}
}

// missingRequired is the hold message naming the labels of the required parameters that resolve to blank.
func missingRequired(connector todosync.Connector, fields todosync.Fields) string {
	labels := todosync.MissingRequiredLabels(connector.Params, fields.Params)
	if len(labels) == 0 {
		return ""
	}
	return todosync.MissingParamsPrefix + strings.Join(labels, todosync.MissingParamsSeparator)
}

// scrubbed is the message stored for a failure: trimmed, without the token and at most 500 characters.
func scrubbed(token, message string) string {
	message = strings.TrimSpace(message)
	if message == "" {
		message = "外部同步失敗"
	}
	return todosync.TruncateChars(todosync.ScrubSecret(message, token), errorTextLimit)
}

func (engine *Engine) noteFailure(ctx context.Context, state *run, connectorID, todoID int64, message string) {
	slog.WarnContext(ctx, "todo sync call failed", "connector_id", connectorID, "todo_id", todoID, "error", message)
	if count := state.stats[connectorID]; count != nil {
		count.failures++
		count.lastError = &message
	}
}

func (engine *Engine) hold(ctx context.Context, state *run, row todo.Todo, connector todosync.Connector, message string) error {
	slog.InfoContext(ctx, "todo sync held a todo for missing parameters", "todo_id", row.ID, "connector_id", connector.ID, "message", message)
	key := todosync.LinkKey{TodoID: row.ID, ConnectorID: connector.ID}
	if err := engine.tolerate(ctx, engine.deps.Links.Hold(ctx, row.ID, connector.ID, message), "hold the push", row.ID, connector.ID); err != nil {
		return err
	}
	link := state.links[key]
	link.LastError = &message
	state.links[key] = link
	return nil
}

func (engine *Engine) failCreate(ctx context.Context, state *run, row todo.Todo, connector todosync.Connector, message string) error {
	engine.noteFailure(ctx, state, connector.ID, row.ID, message)
	key := todosync.LinkKey{TodoID: row.ID, ConnectorID: connector.ID}
	if err := engine.tolerate(ctx, engine.deps.Links.FailCreate(ctx, row.ID, connector.ID, message), "record the failed create", row.ID, connector.ID); err != nil {
		return err
	}
	link := state.links[key]
	link.Active, link.LastError = false, &message
	state.links[key] = link
	return nil
}

// call runs one tool call that outlives a shutdown: it ends with its own timeout.
func (engine *Engine) call(ctx context.Context, connector todosync.Connector, tool string, arguments map[string]any) (todosync.ToolResult, error) {
	return engine.deps.Remote.CallTool(context.WithoutCancel(ctx), connector.URL, connector.Token, tool, arguments)
}

func (engine *Engine) createTodo(ctx context.Context, state *run, connector todosync.Connector, row todo.Todo) error {
	if row.Status != todo.StatusOpen && row.Status != todo.StatusDoing {
		return nil
	}
	if connector.Statuses.Unsynced(row.Status) {
		return nil
	}
	fields := fieldsOf(row)
	applyParams(&fields, connector, row)
	if message := missingRequired(connector, fields); message != "" {
		return engine.hold(ctx, state, row, connector, message)
	}
	rendered, err := todosync.Render(connector.CreateArgs, fields, connector.Statuses, todosync.Create)
	if err != nil {
		return engine.failCreate(ctx, state, row, connector, scrubbed(connector.Token, err.Error()))
	}
	result, err := engine.call(ctx, connector, connector.CreateTool, rendered)
	if err != nil {
		return engine.failCreate(ctx, state, row, connector, scrubbed(connector.Token, err.Error()))
	}
	if result.IsError {
		message := result.Text
		if message == "" {
			message = "外部工具回報失敗"
		}
		return engine.failCreate(ctx, state, row, connector, scrubbed(connector.Token, message))
	}
	externalID, err := todosync.ExtractExternalID(result.Structured, result.Text, connector.IDPath)
	if err != nil {
		return engine.failCreate(ctx, state, row, connector, scrubbed(connector.Token, err.Error()))
	}
	fields.ExternalID = externalID
	hash := hashAfterCreate(connector, fields, rendered)
	activateErr := engine.deps.Links.Activate(ctx, row.ID, connector.ID, externalID, hash, engine.now())
	if errors.Is(activateErr, todosync.ErrReferenceGone) {
		return engine.tolerate(ctx, activateErr, "store the created link", row.ID, connector.ID)
	}
	if activateErr != nil {
		return activateErr
	}
	key := todosync.LinkKey{TodoID: row.ID, ConnectorID: connector.ID}
	state.links[key] = todosync.Link{ExternalID: &externalID, ArgsHash: hash, Active: true}
	if count := state.stats[connector.ID]; count != nil {
		count.successes++
	}
	return nil
}

// hashAfterCreate is the hash of what the next update would send: the update template rendered for the same todo.
func hashAfterCreate(connector todosync.Connector, fields todosync.Fields, created map[string]any) string {
	if connector.UpdateArgs != nil {
		if rendered, err := todosync.Render(connector.UpdateArgs, fields, connector.Statuses, todosync.Update); err == nil {
			return todosync.ArgsHash(rendered)
		}
	}
	return todosync.ArgsHash(created)
}

func (engine *Engine) updateTodo(ctx context.Context, state *run, connector todosync.Connector, row todo.Todo) error {
	if connector.Statuses.Unsynced(row.Status) || connector.UpdateTool == nil || connector.UpdateArgs == nil {
		return nil
	}
	key := todosync.LinkKey{TodoID: row.ID, ConnectorID: connector.ID}
	link := state.links[key]
	if link.ExternalID == nil || *link.ExternalID == "" {
		return nil
	}
	externalID := *link.ExternalID
	fields := fieldsOf(row)
	fields.ExternalID = externalID
	applyParams(&fields, connector, row)
	if message := missingRequired(connector, fields); message != "" {
		return engine.hold(ctx, state, row, connector, message)
	}
	rendered, err := todosync.Render(connector.UpdateArgs, fields, connector.Statuses, todosync.Update)
	if err != nil {
		return engine.failUpdate(ctx, state, row, connector, externalID, scrubbed(connector.Token, err.Error()))
	}
	hash := todosync.ArgsHash(rendered)
	if hash == link.ArgsHash {
		return nil
	}
	result, err := engine.call(ctx, connector, *connector.UpdateTool, rendered)
	if err != nil {
		return engine.failUpdate(ctx, state, row, connector, externalID, scrubbed(connector.Token, err.Error()))
	}
	if result.IsError {
		message := result.Text
		if message == "" {
			message = "外部工具回報失敗"
		}
		return engine.failUpdate(ctx, state, row, connector, externalID, scrubbed(connector.Token, message))
	}
	recorded, err := engine.deps.Links.RecordUpdate(ctx, row.ID, connector.ID, externalID, hash, engine.now())
	if err := engine.tolerate(ctx, err, "store the updated link", row.ID, connector.ID); err != nil {
		return err
	}
	if !recorded {
		slog.WarnContext(ctx, "todo sync did not store an update because the link changed during the call", "todo_id", row.ID, "connector_id", connector.ID)
	} else {
		link.ArgsHash, link.LastError = hash, nil
		state.links[key] = link
	}
	if count := state.stats[connector.ID]; count != nil {
		count.successes++
	}
	return nil
}

func (engine *Engine) failUpdate(ctx context.Context, state *run, row todo.Todo, connector todosync.Connector, externalID, message string) error {
	engine.noteFailure(ctx, state, connector.ID, row.ID, message)
	recorded, err := engine.deps.Links.FailUpdate(ctx, row.ID, connector.ID, externalID, message)
	if err := engine.tolerate(ctx, err, "record the failed update", row.ID, connector.ID); err != nil {
		return err
	}
	if recorded {
		key := todosync.LinkKey{TodoID: row.ID, ConnectorID: connector.ID}
		link := state.links[key]
		link.LastError = &message
		state.links[key] = link
	}
	return nil
}
