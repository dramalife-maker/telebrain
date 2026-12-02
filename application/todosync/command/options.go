package command

import (
	"context"
	"fmt"

	"telebrain/domain/event"
	"telebrain/domain/todosync"
)

// RefreshParamOptions fetches the options of one parameter of a connector now.
type RefreshParamOptions struct {
	store     todosync.ConnectorStore
	refresher todosync.OptionsRefresher
	options   todosync.OptionStore
	publisher event.Publisher
}

// NewRefreshParamOptions creates the command.
func NewRefreshParamOptions(store todosync.ConnectorStore, refresher todosync.OptionsRefresher, options todosync.OptionStore, publisher event.Publisher) *RefreshParamOptions {
	return &RefreshParamOptions{store: store, refresher: refresher, options: options, publisher: publisher}
}

// Handle fetches the options of every parameter of the connector that has an options source, waits for the fetch and
// returns the state of the named parameter: its options, the last success and the failure of the last attempt. A failed
// fetch is not an error of the call; it is the returned state. Failures are todosync.ErrNotFound, todosync.ErrParamNotFound
// and an *todosync.InvalidError for a parameter without an options source.
func (command *RefreshParamOptions) Handle(ctx context.Context, id int64, name string) (todosync.ParamOptions, error) {
	connector, err := command.store.Get(ctx, id)
	if err != nil {
		return todosync.ParamOptions{}, err
	}
	var target *todosync.Param
	for index := range connector.Params {
		if connector.Params[index].Name == name {
			target = &connector.Params[index]
		}
	}
	switch {
	case target == nil:
		return todosync.ParamOptions{}, todosync.ErrParamNotFound
	case target.OptionsSource == nil:
		return todosync.ParamOptions{}, &todosync.InvalidError{Message: "該參數沒有選項來源"}
	}
	if err := command.refresher.Refresh(ctx, id); err != nil {
		return todosync.ParamOptions{}, err
	}
	command.publisher.Publish(event.TopicTodoSync)
	cached, err := command.options.OptionsByConnectors(ctx, []int64{id})
	if err != nil {
		return todosync.ParamOptions{}, fmt.Errorf("read the cached options: %w", err)
	}
	state := cached[id][name]
	if state.Options == nil {
		state.Options = []todosync.Option{}
	}
	return state, nil
}
