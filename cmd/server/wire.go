//go:generate wire
//go:build wireinject

// go generate -x -tags wireinject telebrain/cmd/server
package servercmd

import (
	"context"

	"telebrain/application/settings/command"
	"telebrain/application/settings/query"
	settingsctrl "telebrain/controllers/settings"
	statusctrl "telebrain/controllers/status"
	"telebrain/database/repository"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/environment"
	"telebrain/routers"
	"telebrain/services/supervisor"

	"github.com/google/wire"
)

var (
	// DatabaseSet provides the SQLite connection and the repositories on it.
	DatabaseSet = wire.NewSet(
		provideDatabase,
		repository.NewSettingsRepository,
		wire.Bind(new(settingsdomain.Repository), new(*repository.SettingsRepository)),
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
	wire.Build(DatabaseSet, SettingsSet, RuntimeSet, RouteSet, NewApp)
	return nil, nil, nil
}
