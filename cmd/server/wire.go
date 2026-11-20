//go:generate wire
//go:build wireinject

// go generate -x -tags wireinject telebrain/cmd/server
package servercmd

import (
	"context"

	commonquery "telebrain/application/common/query"
	"telebrain/application/settings/command"
	"telebrain/application/settings/query"
	todocommand "telebrain/application/todo/command"
	todoquery "telebrain/application/todo/query"
	todotypecommand "telebrain/application/todotype/command"
	todotypequery "telebrain/application/todotype/query"
	mcpctrl "telebrain/controllers/mcp"
	settingsctrl "telebrain/controllers/settings"
	statusctrl "telebrain/controllers/status"
	todoctrl "telebrain/controllers/todo"
	todotypectrl "telebrain/controllers/todotype"
	"telebrain/database/repository"
	"telebrain/domain/event"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	tododomain "telebrain/domain/todo"
	"telebrain/environment"
	"telebrain/routers"
	"telebrain/services/events"
	"telebrain/services/mcp"
	"telebrain/services/supervisor"

	"github.com/google/wire"
)

var (
	// DatabaseSet provides the SQLite connection and the repositories on it.
	DatabaseSet = wire.NewSet(
		provideDatabase,
		repository.NewSettingsRepository,
		wire.Bind(new(settingsdomain.Repository), new(*repository.SettingsRepository)),
		repository.NewTodoRepository,
		wire.Bind(new(tododomain.Repository), new(*repository.TodoRepository)),
		repository.NewTodoTypeRepository,
		wire.Bind(new(tododomain.TypeRepository), new(*repository.TodoTypeRepository)),
		repository.NewConnectorRepository,
		wire.Bind(new(tododomain.ConnectorReader), new(*repository.ConnectorRepository)),
	)

	// EventSet provides the change-event hub every command publishes to.
	EventSet = wire.NewSet(
		provideEventHub,
		wire.Bind(new(event.Publisher), new(*events.Hub)),
		provideEventsController,
	)

	// TodoSet provides the todo and todo type use cases and their controllers.
	TodoSet = wire.NewSet(
		provideClock,
		commonquery.NewGetTimezone,
		commonquery.NewGetExternalDestination,
		wire.Bind(new(todocommand.TimezoneProvider), new(*commonquery.GetTimezone)),
		wire.Bind(new(todoquery.TimezoneProvider), new(*commonquery.GetTimezone)),
		wire.Bind(new(todoquery.DestinationProvider), new(*commonquery.GetExternalDestination)),
		todocommand.NewCreateTodo,
		todocommand.NewUpdateTodo,
		todocommand.NewSetTodoStatus,
		todoquery.NewListActiveTodos,
		todoquery.NewListCompletedTodos,
		todoquery.NewListTodosByStatus,
		todoquery.NewGetTodo,
		todotypecommand.NewCreateTodoType,
		todotypecommand.NewUpdateTodoType,
		todotypecommand.NewDeleteTodoType,
		todotypequery.NewListTodoTypes,
		todotypequery.NewGetTypeCatalog,
		todoctrl.NewController,
		todotypectrl.NewController,
	)

	// MCPSet provides the MCP todo tools and the guarded endpoint.
	MCPSet = wire.NewSet(
		mcp.NewTodoTools,
		mcp.NewHandler,
		mcpctrl.NewController,
	)

	// SettingsSet provides the settings use cases and their controller.
	SettingsSet = wire.NewSet(
		query.NewGetConfig,
		command.NewSaveConfig,
		command.NewApplyConfig,
		settingsctrl.NewController,
	)

	// RuntimeSet provides the process state, the apply gate and the supervisor.
	RuntimeSet = wire.NewSet(
		supervisor.NewState,
		wire.Bind(new(command.Runtime), new(*supervisor.State)),
		wire.Bind(new(runtimedomain.StatusProvider), new(*supervisor.State)),
		wire.Bind(new(mcpctrl.TokenProvider), new(*supervisor.State)),
		supervisor.NewApplyGate,
		wire.Bind(new(command.Applier), new(*supervisor.ApplyGate)),
		provideOutput,
		provideSupervisorDependencies,
		provideSupervisor,
	)

	// RouteSet provides the HTTP routes.
	RouteSet = wire.NewSet(
		statusctrl.NewController,
		routers.NewConsole,
	)
)

// InitializeApp assembles the server for the given startup options.
func InitializeApp(ctx context.Context, options environment.Options, telegramBaseURL TelegramBaseURL) (*App, func(), error) {
	wire.Build(DatabaseSet, EventSet, TodoSet, MCPSet, SettingsSet, RuntimeSet, RouteSet, NewApp)
	return nil, nil, nil
}
