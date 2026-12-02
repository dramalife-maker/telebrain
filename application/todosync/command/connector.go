// Package command holds the todo sync write use cases; each publishes the change topics after its write succeeds.
package command

import (
	"context"
	"fmt"
	"strings"

	"telebrain/domain/event"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"
)

// CreateConnector stores a new connector.
type CreateConnector struct {
	store     todosync.ConnectorStore
	publisher event.Publisher
	options   todosync.OptionsRefresher
}

// NewCreateConnector creates the command; options fetches the parameter options after a save and may be nil.
func NewCreateConnector(store todosync.ConnectorStore, publisher event.Publisher, options todosync.OptionsRefresher) *CreateConnector {
	return &CreateConnector{store: store, publisher: publisher, options: options}
}

// Handle checks the input, stores the connector and returns its id; the parameter options are fetched in the background
// and a failed fetch does not fail the call. A refused input is a *todosync.InvalidError.
func (command *CreateConnector) Handle(ctx context.Context, input todosync.Input) (int64, error) {
	connector, err := todosync.Normalize(input)
	if err != nil {
		return 0, err
	}
	id, err := command.store.Add(ctx, connector)
	if err != nil {
		return 0, err
	}
	command.publisher.Publish(event.TopicTodoSync)
	refreshOptions(command.options, id, connector.Params)
	return id, nil
}

// refreshOptions starts the background fetch of the parameter options when any parameter has an options source.
func refreshOptions(refresher todosync.OptionsRefresher, id int64, params []todosync.Param) {
	if refresher != nil && todosync.HasOptionsSource(params) {
		refresher.RefreshAsync(id)
	}
}

// OptionalString distinguishes an omitted field (Set false) from null (Set true, nil Value) and a text.
type OptionalString struct {
	Set   bool
	Value *string
}

// OptionalValue distinguishes an omitted field (Set false) from null (Set true, nil Value) and a JSON value.
type OptionalValue struct {
	Set   bool
	Value any
}

// ConnectorPatch is the fields of a connector update that were sent; the others keep their stored value.
type ConnectorPatch struct {
	Name, URL, Token, CreateTool, IDPath *string
	Enabled                              *bool
	// CreateArgs, StatusMap and Params are nil when omitted.
	CreateArgs, StatusMap, Params any
	UpdateTool                    OptionalString
	UpdateArgs                    OptionalValue
}

// UpdateConnector changes the fields of a connector that a patch carries.
type UpdateConnector struct {
	store     todosync.ConnectorStore
	publisher event.Publisher
	options   todosync.OptionsRefresher
}

// NewUpdateConnector creates the command; options fetches the parameter options after a save and may be nil.
func NewUpdateConnector(store todosync.ConnectorStore, publisher event.Publisher, options todosync.OptionsRefresher) *UpdateConnector {
	return &UpdateConnector{store: store, publisher: publisher, options: options}
}

// Handle applies the patch to the stored connector and checks the result as a new connector. The stored token is kept
// unless the patch carries one; a patch that changes the URL without a token clears it, so a token is never sent to a
// server it was not given for. A blank update tool clears the update tool and its template. Failures are
// todosync.ErrNotFound and *todosync.InvalidError. The parameter options are fetched in the background after the save.
func (command *UpdateConnector) Handle(ctx context.Context, id int64, patch ConnectorPatch) error {
	current, err := command.store.Get(ctx, id)
	if err != nil {
		return err
	}
	input := todosync.Input{
		Name: current.Name, Enabled: current.Enabled, URL: current.URL, Token: current.Token, CreateTool: current.CreateTool,
		CreateArgs: current.CreateArgs, IDPath: current.IDPath, StatusMap: current.Statuses.JSON(), Params: paramsValue(current.Params),
	}
	if patch.Name != nil {
		input.Name = *patch.Name
	}
	if patch.CreateTool != nil {
		input.CreateTool = *patch.CreateTool
	}
	if patch.IDPath != nil {
		input.IDPath = *patch.IDPath
	}
	if patch.Enabled != nil {
		input.Enabled = *patch.Enabled
	}
	if patch.URL != nil {
		input.URL = *patch.URL
	}
	switch {
	case patch.Token != nil:
		input.Token = *patch.Token
	case patch.URL != nil && strings.TrimSpace(*patch.URL) != current.URL:
		input.Token = ""
	}
	if patch.CreateArgs != nil {
		input.CreateArgs = patch.CreateArgs
	}
	if patch.StatusMap != nil {
		input.StatusMap = patch.StatusMap
	}
	if patch.Params != nil {
		input.Params = patch.Params
	}
	input.UpdateTool, input.UpdateArgs = patchedUpdate(current, patch)

	connector, err := todosync.Normalize(input)
	if err != nil {
		return err
	}
	if err := command.store.Replace(ctx, id, connector); err != nil {
		return err
	}
	command.publisher.Publish(event.TopicTodoSync)
	refreshOptions(command.options, id, connector.Params)
	return nil
}

func paramsValue(params []todosync.Param) any {
	values := make([]any, 0, len(params))
	for _, param := range params {
		object := map[string]any{"name": param.Name, "label": param.Label, "description": param.Description, "required": param.Required, "default": nil}
		if param.Default != nil {
			object["default"] = *param.Default
		}
		if source := param.OptionsSource; source != nil {
			object["options_source"] = map[string]any{"tool": source.Tool, "args": source.Args, "list_path": source.ListPath, "value_path": source.ValuePath, "label_path": source.LabelPath}
		}
		values = append(values, object)
	}
	return values
}

// patchedUpdate is the update tool and template after the patch; a blank tool has no template.
func patchedUpdate(current todosync.Connector, patch ConnectorPatch) (*string, any) {
	tool := current.UpdateTool
	var args any
	if current.UpdateArgs != nil {
		args = current.UpdateArgs
	}
	if patch.UpdateTool.Set {
		tool = patch.UpdateTool.Value
	}
	if patch.UpdateArgs.Set {
		args = patch.UpdateArgs.Value
	}
	if tool == nil || strings.TrimSpace(*tool) == "" {
		return nil, nil
	}
	return tool, args
}

// DeleteConnector removes a connector; the types and the default connector that used it are cleared and its links
// and run deleted.
type DeleteConnector struct {
	store     todosync.ConnectorStore
	publisher event.Publisher
}

// NewDeleteConnector creates the command.
func NewDeleteConnector(store todosync.ConnectorStore, publisher event.Publisher) *DeleteConnector {
	return &DeleteConnector{store: store, publisher: publisher}
}

// Handle deletes the connector, or returns todosync.ErrNotFound.
func (command *DeleteConnector) Handle(ctx context.Context, id int64) error {
	if err := command.store.Delete(ctx, id); err != nil {
		return err
	}
	command.publisher.Publish(event.TopicTodoSync)
	command.publisher.Publish(event.TopicTodos)
	return nil
}

// SettingsPatch is the routing settings of an update that were sent.
type SettingsPatch struct {
	IntervalHours *int64
	// DefaultConnector is the default connector: omitted, null or an id.
	DefaultConnector todo.OptionalInt64
}

// SaveSettings changes the sync interval and the default connector.
type SaveSettings struct {
	store     todosync.SettingsStore
	publisher event.Publisher
}

// NewSaveSettings creates the command.
func NewSaveSettings(store todosync.SettingsStore, publisher event.Publisher) *SaveSettings {
	return &SaveSettings{store: store, publisher: publisher}
}

// Handle applies the patch to the stored settings and returns the result. A refused interval or an unknown connector
// is a *todosync.InvalidError and changes nothing.
func (command *SaveSettings) Handle(ctx context.Context, patch SettingsPatch) (todosync.Settings, error) {
	settings, err := command.store.Settings(ctx)
	if err != nil {
		return todosync.Settings{}, err
	}
	if patch.IntervalHours != nil {
		settings.IntervalHours = *patch.IntervalHours
	}
	if patch.DefaultConnector.Set {
		settings.DefaultConnectorID = patch.DefaultConnector.Value
	}
	if err := todosync.ValidateSettings(settings); err != nil {
		return todosync.Settings{}, err
	}
	if err := command.store.SaveSettings(ctx, settings); err != nil {
		return todosync.Settings{}, fmt.Errorf("save the sync settings: %w", err)
	}
	command.publisher.Publish(event.TopicTodoSync)
	return settings, nil
}
