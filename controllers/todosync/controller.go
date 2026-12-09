// Package todosync serves the todo connector and todo sync API of the console.
package todosync

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"telebrain/application/todosync/command"
	"telebrain/application/todosync/query"
	"telebrain/controllers/handler"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"

	errorpkg "pkg/error"
	"pkg/taipei"

	"github.com/gofiber/fiber/v3"
)

const (
	unparsable    = "請求無法解析"
	databaseError = "外部同步資料庫失敗"
	missingTodo   = "找不到該待辦"
)

// Controller handles /api/todo-connectors and /api/todo-sync.
type Controller struct {
	list       *query.ListConnectors
	create     *command.CreateConnector
	update     *command.UpdateConnector
	remove     *command.DeleteConnector
	probe      *query.ProbeTools
	tools      *query.ListConnectorTools
	preview    *query.PreviewConnector
	testPush   *query.TestPush
	settings   *query.GetSettings
	saveConfig *command.SaveSettings
	status     *query.GetStatus
	trigger    todosync.Trigger
	suggest    *query.SuggestConnector
	refresh    *command.RefreshParamOptions
	options    *query.PreviewOptions
}

// NewController creates the controller.
func NewController(
	list *query.ListConnectors,
	create *command.CreateConnector,
	update *command.UpdateConnector,
	remove *command.DeleteConnector,
	probe *query.ProbeTools,
	tools *query.ListConnectorTools,
	preview *query.PreviewConnector,
	testPush *query.TestPush,
	settings *query.GetSettings,
	saveConfig *command.SaveSettings,
	status *query.GetStatus,
	trigger todosync.Trigger,
	suggest *query.SuggestConnector,
	refresh *command.RefreshParamOptions,
	options *query.PreviewOptions,
) *Controller {
	return &Controller{
		list: list, create: create, update: update, remove: remove, probe: probe, tools: tools, preview: preview, testPush: testPush,
		settings: settings, saveConfig: saveConfig, status: status, trigger: trigger, suggest: suggest, refresh: refresh, options: options,
	}
}

// Object is a JSON request body whose fields are read one by one, so that an omitted field, null and a value of the
// wrong type can be told apart.
type Object struct {
	fields map[string]json.RawMessage
}

// UnmarshalJSON implements json.Unmarshaler; the body must be a JSON object.
func (object *Object) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &object.fields)
}

// isNull reports whether the raw value is JSON null.
func isNull(raw json.RawMessage) bool { return strings.TrimSpace(string(raw)) == "null" }

// text reads a string field; ok is false when the field is not a string, found when it is present.
func (object Object) text(key string) (value string, found, ok bool) {
	raw, found := object.fields[key]
	if !found {
		return "", false, true
	}
	if json.Unmarshal(raw, &value) != nil || isNull(raw) {
		return "", true, false
	}
	return value, true, true
}

// optionalText reads a field that may be omitted, null or a string.
func (object Object) optionalText(key string) (command.OptionalString, bool) {
	raw, found := object.fields[key]
	if !found {
		return command.OptionalString{}, true
	}
	if isNull(raw) {
		return command.OptionalString{Set: true}, true
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return command.OptionalString{}, false
	}
	return command.OptionalString{Set: true, Value: &value}, true
}

func (object Object) flag(key string) (value, found, ok bool) {
	raw, found := object.fields[key]
	if !found {
		return false, false, true
	}
	if json.Unmarshal(raw, &value) != nil || isNull(raw) {
		return false, true, false
	}
	return value, true, true
}

// any reads a field of any JSON type, keeping numbers as written; null is nil.
func (object Object) any(key string) (value any, found bool) {
	raw, found := object.fields[key]
	if !found {
		return nil, false
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	_ = decoder.Decode(&value)
	return value, true
}

// integer reads a field that may be omitted, null or an integer.
func (object Object) integer(key string) (value todo.OptionalInt64, ok bool) {
	raw, found := object.fields[key]
	if !found {
		return todo.OptionalInt64{}, true
	}
	if isNull(raw) {
		return todo.OptionalInt64{Set: true}, true
	}
	var number int64
	if json.Unmarshal(raw, &number) != nil {
		return todo.OptionalInt64{}, false
	}
	return todo.OptionalInt64{Set: true, Value: &number}, true
}

func badBody() error { return errorpkg.ErrInvalidParameter.Err().WithMessage(unparsable) }

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("id 須為整數")
	}
	return id, nil
}

// describe maps an application failure to the error the console shows.
func describe(err error) error {
	var invalid *todosync.InvalidError
	var upstream *query.UpstreamError
	var analysis *query.AnalysisError
	switch {
	case errors.As(err, &invalid):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", invalid.Message)
	case errors.Is(err, todosync.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("%s", todosync.ErrNotFound.Error())
	case errors.Is(err, todosync.ErrParamNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("%s", todosync.ErrParamNotFound.Error())
	case errors.Is(err, todo.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage(missingTodo)
	case errors.As(err, &analysis) && analysis.TimedOut:
		failure := errorpkg.ErrUnknown.Err().WithMessage("%s", analysis.Message)
		failure.StatusCode = http.StatusGatewayTimeout
		return failure
	case errors.As(err, &analysis):
		failure := errorpkg.ErrUnknown.Err().WithMessage("%s", analysis.Message)
		failure.StatusCode = http.StatusBadGateway
		return failure
	case errors.As(err, &upstream):
		failure := errorpkg.ErrUnknown.Err().WithMessage("%s", upstream.Message)
		failure.StatusCode = http.StatusBadGateway
		return failure
	default:
		return errorpkg.ErrUnknown.Err().WithMessage(databaseError).WithCause(err)
	}
}

// ParamJSON is a parameter definition with the cached choices of its options source: the choices in fetch order, the time
// of the last successful fetch (YYYY-MM-DD HH:MM, Taiwan time) and the failure of the last attempt. A parameter without
// an options source has no choices, no time and no failure.
type ParamJSON struct {
	todosync.Param
	Options          []todosync.Option `json:"options"`
	OptionsFetchedAt *string           `json:"options_fetched_at"`
	OptionsError     *string           `json:"options_error"`
}

const optionsTimeLayout = "2006-01-02 15:04"

func paramJSON(param todosync.Param, state todosync.ParamOptions) ParamJSON {
	shown := ParamJSON{Param: param, Options: state.Options, OptionsError: state.Error}
	if shown.Options == nil {
		shown.Options = []todosync.Option{}
	}
	if state.FetchedAt != nil {
		text := state.FetchedAt.In(taipei.Location).Format(optionsTimeLayout)
		shown.OptionsFetchedAt = &text
	}
	return shown
}

// ConnectorJSON is a connector as the console sees it: the token is never part of it, only whether one is set and its
// last four characters.
type ConnectorJSON struct {
	ID         int64          `json:"id"`
	Name       string         `json:"name"`
	Enabled    bool           `json:"enabled"`
	URL        string         `json:"url"`
	TokenSet   bool           `json:"token_set"`
	TokenHint  string         `json:"token_hint"`
	CreateTool string         `json:"create_tool"`
	CreateArgs map[string]any `json:"create_args"`
	IDPath     string         `json:"id_path"`
	UpdateTool *string        `json:"update_tool"`
	UpdateArgs map[string]any `json:"update_args"`
	StatusMap  map[string]any `json:"status_map"`
	Params     []ParamJSON    `json:"params"`
}

func publicConnector(view query.ConnectorView) ConnectorJSON {
	connector := view.Connector
	params := make([]ParamJSON, 0, len(connector.Params))
	for _, param := range connector.Params {
		params = append(params, paramJSON(param, view.Options[param.Name]))
	}
	return ConnectorJSON{
		ID: connector.ID, Name: connector.Name, Enabled: connector.Enabled, URL: connector.URL, TokenSet: connector.Token != "",
		TokenHint: todosync.TokenHint(connector.Token), CreateTool: connector.CreateTool, CreateArgs: connector.CreateArgs, IDPath: connector.IDPath,
		UpdateTool: connector.UpdateTool, UpdateArgs: connector.UpdateArgs, StatusMap: connector.Statuses.JSON(), Params: params,
	}
}

// List returns the connectors.
func (controller *Controller) List(req *handler.EmptyRequest) error {
	views, err := controller.list.Handle(req.Ctx.Context())
	if err != nil {
		return describe(err)
	}
	listed := make([]ConnectorJSON, 0, len(views))
	for _, view := range views {
		listed = append(listed, publicConnector(view))
	}
	return req.Ctx.JSON(fiber.Map{"ok": true, "connectors": listed})
}

// ParamDefJSON is a parameter definition as the Mini App todo sheet reads it: the name, texts, requirement, default and
// the cached choices; nothing that says where the choices come from or why a fetch failed.
type ParamDefJSON struct {
	Name        string            `json:"name"`
	Label       string            `json:"label"`
	Description string            `json:"description"`
	Required    bool              `json:"required"`
	Default     *string           `json:"default"`
	Options     []todosync.Option `json:"options"`
}

// ParamDefs returns, for the todo editor of the Mini App, the parameter definitions of every connector and the default
// connector: no URL, token, tool or template.
func (controller *Controller) ParamDefs(req *handler.EmptyRequest) error {
	views, err := controller.list.Handle(req.Ctx.Context())
	if err != nil {
		return describe(err)
	}
	settings, err := controller.settings.Handle(req.Ctx.Context())
	if err != nil {
		return describe(err)
	}
	type connectorDefs struct {
		ID     int64          `json:"id"`
		Params []ParamDefJSON `json:"params"`
	}
	listed := make([]connectorDefs, 0, len(views))
	for _, view := range views {
		params := make([]ParamDefJSON, 0, len(view.Params))
		for _, param := range view.Params {
			options := view.Options[param.Name].Options
			if options == nil {
				options = []todosync.Option{}
			}
			params = append(params, ParamDefJSON{Name: param.Name, Label: param.Label, Description: param.Description, Required: param.Required, Default: param.Default, Options: options})
		}
		listed = append(listed, connectorDefs{ID: view.ID, Params: params})
	}
	return req.Ctx.JSON(fiber.Map{"ok": true, "connectors": listed, "default_connector_id": settings.DefaultConnectorID})
}

// Create stores a connector.
func (controller *Controller) Create(req *handler.BodyRequest[Object]) error {
	body := req.Body
	input := todosync.Input{Enabled: true}
	var ok bool
	var found bool
	if input.Name, found, ok = body.text("name"); !found || !ok {
		return badBody()
	}
	if input.URL, found, ok = body.text("url"); !found || !ok {
		return badBody()
	}
	if input.CreateTool, found, ok = body.text("create_tool"); !found || !ok {
		return badBody()
	}
	if input.IDPath, found, ok = body.text("id_path"); !found || !ok {
		return badBody()
	}
	if input.CreateArgs, found = body.any("create_args"); !found {
		return badBody()
	}
	if input.StatusMap, found = body.any("status_map"); !found {
		return badBody()
	}
	if enabled, present, valid := body.flag("enabled"); !valid {
		return badBody()
	} else if present {
		input.Enabled = enabled
	}
	if input.Token, _, ok = body.text("token"); !ok {
		return badBody()
	}
	tool, valid := body.optionalText("update_tool")
	if !valid {
		return badBody()
	}
	input.UpdateTool = tool.Value
	input.UpdateArgs, _ = body.any("update_args")
	if params, present := body.any("params"); present {
		input.Params = params
	} else {
		input.Params = []any{}
	}
	id, err := controller.create.Handle(req.Ctx.Context(), input)
	if err != nil {
		return describe(err)
	}
	return req.Ctx.Status(fiber.StatusCreated).JSON(fiber.Map{"ok": true, "id": id})
}

// Update changes the fields of the connector of the id path parameter that the body carries.
func (controller *Controller) Update(req *handler.BodyRequest[Object]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	body := req.Body
	var patch command.ConnectorPatch
	for key, target := range map[string]**string{"name": &patch.Name, "url": &patch.URL, "create_tool": &patch.CreateTool, "id_path": &patch.IDPath, "token": &patch.Token} {
		value, found, ok := body.text(key)
		if !ok {
			return badBody()
		}
		if found {
			text := value
			*target = &text
		}
	}
	enabled, present, ok := body.flag("enabled")
	if !ok {
		return badBody()
	}
	if present {
		patch.Enabled = &enabled
	}
	patch.CreateArgs, _ = body.any("create_args")
	patch.StatusMap, _ = body.any("status_map")
	patch.Params, _ = body.any("params")
	if patch.UpdateTool, ok = body.optionalText("update_tool"); !ok {
		return badBody()
	}
	if value, found := body.any("update_args"); found {
		patch.UpdateArgs = command.OptionalValue{Set: true, Value: value}
	}
	if err := controller.update.Handle(req.Ctx.Context(), id, patch); err != nil {
		return describe(err)
	}
	return req.Ctx.JSON(fiber.Map{"ok": true})
}

// Delete removes the connector of the id path parameter.
func (controller *Controller) Delete(req *handler.EmptyRequest) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	if err := controller.remove.Handle(req.Ctx.Context(), id); err != nil {
		return describe(err)
	}
	return req.Ctx.JSON(fiber.Map{"ok": true})
}

type toolJSON struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	InputSchema any     `json:"input_schema"`
}

func toolsResponse(tools []todosync.RemoteTool) fiber.Map {
	listed := make([]toolJSON, 0, len(tools))
	for _, tool := range tools {
		listed = append(listed, toolJSON{Name: tool.Name, Description: tool.Description, InputSchema: tool.InputSchema})
	}
	return fiber.Map{"ok": true, "tools": listed}
}

// probeOf reads the server to look at from the body of a probe or a suggestion: its url, the token entered and the id of
// the connector being edited.
func probeOf(body Object) (query.Probe, error) {
	url, found, ok := body.text("url")
	if !found || !ok {
		return query.Probe{}, badBody()
	}
	probe := query.Probe{URL: url}
	if raw, present := body.fields["token"]; present && !isNull(raw) {
		token, _, valid := body.text("token")
		if !valid {
			return query.Probe{}, badBody()
		}
		probe.Token = &token
	}
	identifier, valid := body.integer("id")
	if !valid {
		return query.Probe{}, badBody()
	}
	probe.ID = identifier.Value
	return probe, nil
}

// ProbeTools lists the tools of a server that is not saved as a connector yet.
func (controller *Controller) ProbeTools(req *handler.BodyRequest[Object]) error {
	probe, err := probeOf(req.Body)
	if err != nil {
		return err
	}
	tools, err := controller.probe.Handle(req.Ctx.Context(), probe)
	if err != nil {
		return describe(err)
	}
	return req.Ctx.JSON(toolsResponse(tools))
}

// Suggest has an agent propose the settings of a connector for the tools of a server that is not saved yet; it saves
// nothing.
func (controller *Controller) Suggest(req *handler.BodyRequest[Object]) error {
	probe, err := probeOf(req.Body)
	if err != nil {
		return err
	}
	suggestion, err := controller.suggest.Handle(req.Ctx.Context(), probe)
	if err != nil {
		return describe(err)
	}
	return req.Ctx.JSON(fiber.Map{
		"ok": true, "create_tool": suggestion.CreateTool, "create_args": suggestion.CreateArgs,
		"update_tool": suggestion.UpdateTool, "update_args": suggestion.UpdateArgs, "id_path": suggestion.IDPath,
		"status_map": suggestion.StatusMap.JSON(), "params": suggestedParams(suggestion), "notes": suggestion.Notes,
		"instruction": suggestion.Instruction,
	})
}

// suggestedParamJSON is a suggested parameter with what sampling its options source gave: options, or options_note.
type suggestedParamJSON struct {
	todosync.Param
	Options     []todosync.Option `json:"options,omitempty"`
	OptionsNote string            `json:"options_note,omitempty"`
}

func suggestedParams(suggestion todosync.Suggestion) []suggestedParamJSON {
	listed := make([]suggestedParamJSON, 0, len(suggestion.Params))
	for _, param := range suggestion.Params {
		sampled := suggestion.Sampled[param.Name]
		listed = append(listed, suggestedParamJSON{Param: param, Options: sampled.Options, OptionsNote: sampled.Note})
	}
	return listed
}

// OptionsPreview fetches the choices of an options source from the server of a connector that is not saved yet, or whose
// dialog has unsaved changes; it saves nothing. A failing server is a 200 with options_error.
func (controller *Controller) OptionsPreview(req *handler.BodyRequest[Object]) error {
	probe, err := probeOf(req.Body)
	if err != nil {
		return err
	}
	source, found := req.Body.any("options_source")
	if !found {
		return badBody()
	}
	preview, err := controller.options.Handle(req.Ctx.Context(), probe, source)
	if err != nil {
		return describe(err)
	}
	var failure *string
	if preview.Error != "" {
		failure = &preview.Error
	}
	return req.Ctx.JSON(fiber.Map{"ok": true, "options": preview.Options, "options_error": failure})
}

// RefreshOptions fetches the options of the parameter named by the name path parameter now and returns what is cached
// afterwards; a failed fetch is shown as options_error with the previous options.
func (controller *Controller) RefreshOptions(req *handler.EmptyRequest) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	state, err := controller.refresh.Handle(req.Ctx.Context(), id, req.Ctx.Params("name"))
	if err != nil {
		return describe(err)
	}
	shown := paramJSON(todosync.Param{}, state)
	return req.Ctx.JSON(fiber.Map{"ok": true, "options": shown.Options, "options_fetched_at": shown.OptionsFetchedAt, "options_error": shown.OptionsError})
}

// Tools lists the tools of the server of the connector of the id path parameter.
func (controller *Controller) Tools(req *handler.EmptyRequest) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	tools, err := controller.tools.Handle(req.Ctx.Context(), id)
	if err != nil {
		return describe(err)
	}
	return req.Ctx.JSON(toolsResponse(tools))
}

// Preview renders the templates of the connector of the id path parameter for a todo or a sample; the body is optional.
func (controller *Controller) Preview(req *handler.EmptyRequest) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	var todoID *int64
	if body := strings.TrimSpace(string(req.Ctx.Body())); body != "" {
		var object Object
		if json.Unmarshal([]byte(body), &object) == nil && object.fields != nil {
			identifier, valid := object.integer("todo_id")
			if !valid {
				return badBody()
			}
			todoID = identifier.Value
		} else if body != "null" {
			return badBody()
		}
	}
	preview, err := controller.preview.Handle(req.Ctx.Context(), id, todoID)
	if err != nil {
		return describe(err)
	}
	var updateArgs any
	if preview.UpdateArgs != nil {
		updateArgs = preview.UpdateArgs
	}
	return req.Ctx.JSON(fiber.Map{"ok": true, "create_args": preview.CreateArgs, "update_args": updateArgs})
}

// testPushParams reads the optional body of a test push: an object whose optional params is an object of string values.
func testPushParams(raw []byte) (map[string]string, error) {
	body := strings.TrimSpace(string(raw))
	if body == "" || body == "null" {
		return nil, nil
	}
	var object Object
	if json.Unmarshal([]byte(body), &object) != nil || object.fields == nil {
		return nil, badBody()
	}
	field, found := object.fields["params"]
	if !found || isNull(field) {
		return nil, nil
	}
	var params map[string]string
	if json.Unmarshal(field, &params) != nil {
		return nil, badBody()
	}
	return params, nil
}

// TestPush calls the create tool of the connector of the id path parameter once with a sample todo; the optional body
// carries the values of its parameters.
func (controller *Controller) TestPush(req *handler.EmptyRequest) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	params, err := testPushParams(req.Ctx.Body())
	if err != nil {
		return err
	}
	result, err := controller.testPush.Handle(req.Ctx.Context(), id, params)
	if err != nil {
		return describe(err)
	}
	switch result.Outcome {
	case query.PushRead:
		return req.Ctx.JSON(fiber.Map{"ok": true, "arguments": result.Arguments, "result": result.Result, "external_id": result.ExternalID})
	case query.PushUnreadable:
		return req.Ctx.JSON(fiber.Map{"ok": false, "error": result.Error, "arguments": result.Arguments, "result": result.Result})
	case query.PushToolError:
		return req.Ctx.Status(fiber.StatusBadGateway).JSON(fiber.Map{"ok": false, "error": result.Error, "arguments": result.Arguments, "result": result.Result})
	default:
		return req.Ctx.Status(fiber.StatusBadGateway).JSON(fiber.Map{"ok": false, "error": result.Error, "arguments": result.Arguments})
	}
}

func settingsResponse(settings todosync.Settings) fiber.Map {
	return fiber.Map{"ok": true, "interval_hours": settings.IntervalHours, "default_connector_id": settings.DefaultConnectorID}
}

// GetSettings returns the sync interval and the default connector.
func (controller *Controller) GetSettings(req *handler.EmptyRequest) error {
	settings, err := controller.settings.Handle(req.Ctx.Context())
	if err != nil {
		return describe(err)
	}
	return req.Ctx.JSON(settingsResponse(settings))
}

// PatchSettings changes the sync interval and the default connector that the body carries.
func (controller *Controller) PatchSettings(req *handler.BodyRequest[Object]) error {
	var patch command.SettingsPatch
	if raw, found := req.Body.fields["interval_hours"]; found {
		var hours int64
		if json.Unmarshal(raw, &hours) != nil {
			return badBody()
		}
		patch.IntervalHours = &hours
	}
	identifier, valid := req.Body.integer("default_connector_id")
	if !valid {
		return badBody()
	}
	patch.DefaultConnector = identifier
	settings, err := controller.saveConfig.Handle(req.Ctx.Context(), patch)
	if err != nil {
		return describe(err)
	}
	return req.Ctx.JSON(settingsResponse(settings))
}

type connectorStatusJSON struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	StartedAt *string `json:"started_at"`
	EndedAt   *string `json:"ended_at"`
	Successes int64   `json:"successes"`
	Failures  int64   `json:"failures"`
	LastError *string `json:"last_error"`
	Pending   int64   `json:"pending"`
	// MissingTodos counts the todos held for missing parameters; MissingParams counts them per parameter label.
	MissingTodos  int64              `json:"missing_todos"`
	MissingParams []missingParamJSON `json:"missing_params"`
}

type missingParamJSON struct {
	Label string `json:"label"`
	Todos int64  `json:"todos"`
}

// Status returns whether a run is in progress and the last run of every connector.
func (controller *Controller) Status(req *handler.EmptyRequest) error {
	status, err := controller.status.Handle(req.Ctx.Context())
	if err != nil {
		return errorpkg.ErrUnknown.Err().WithMessage("讀取同步狀態失敗").WithCause(err)
	}
	connectors := make([]connectorStatusJSON, 0, len(status.Connectors))
	for _, connector := range status.Connectors {
		missing := make([]missingParamJSON, 0, len(connector.MissingParams))
		for _, param := range connector.MissingParams {
			missing = append(missing, missingParamJSON{Label: param.Label, Todos: param.Todos})
		}
		connectors = append(connectors, connectorStatusJSON{
			ID: connector.ID, Name: connector.Name, StartedAt: connector.StartedAt, EndedAt: connector.EndedAt, Successes: connector.Successes,
			Failures: connector.Failures, LastError: connector.LastError, Pending: connector.Pending,
			MissingTodos: connector.MissingTodos, MissingParams: missing,
		})
	}
	return req.Ctx.JSON(fiber.Map{"ok": true, "running": status.Running, "connectors": connectors})
}

// Run starts a sync run now: 202 when it started, 409 while a run is in progress.
func (controller *Controller) Run(req *handler.EmptyRequest) error {
	switch err := controller.trigger.Trigger(); {
	case err == nil:
		return req.Ctx.Status(fiber.StatusAccepted).JSON(fiber.Map{"ok": true})
	case errors.Is(err, todosync.ErrBusy):
		return req.Ctx.Status(fiber.StatusConflict).JSON(fiber.Map{"ok": false, "error": todosync.ErrBusy.Error()})
	case errors.Is(err, todosync.ErrNotReady):
		return errorpkg.ErrServiceUnavailable.Err().WithMessage("服務未就緒，無法管理外部同步")
	default:
		return describe(err)
	}
}
