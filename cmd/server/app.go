package servercmd

import (
	"context"
	"io"
	"os"

	"telebrain/services/supervisor"
)

// TelegramBaseURL is the Telegram Bot API base URL without a trailing slash.
type TelegramBaseURL string

// App is the assembled server.
type App struct {
	supervisor *supervisor.Supervisor
	state      *supervisor.State
}

// NewApp wraps the supervisor and the runtime state it maintains.
func NewApp(supervisorInstance *supervisor.Supervisor, state *supervisor.State) *App {
	return &App{supervisor: supervisorInstance, state: state}
}

// State is the runtime state: the mode and the address the console is served at.
func (app *App) State() *supervisor.State { return app.state }

// Run serves until ctx ends or the running mode cannot start.
func (app *App) Run(ctx context.Context) error {
	return app.supervisor.Run(ctx)
}

// provideOutput returns where the setup-mode URL is written.
func provideOutput() io.Writer { return os.Stdout }

// provideSupervisor builds the supervisor from its collaborators.
func provideSupervisor(dependencies supervisor.Dependencies) *supervisor.Supervisor {
	return supervisor.New(dependencies)
}
