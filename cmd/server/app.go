package servercmd

import (
	"context"
	"io"
	"net/url"
	"os"
	"time"

	"telebrain/services/desktop/selfupdate"
	"telebrain/services/events"
	"telebrain/services/supervisor"
	"telebrain/services/usage"
)

// TelegramBaseURL is the Telegram Bot API base URL without a trailing slash.
type TelegramBaseURL string

// InboxFeedURL is the base URL of the inbox test feed that replaces the MTProto receive; URL is nil when none is set.
type InboxFeedURL struct{ URL *url.URL }

// TestTickTriggers says whether the routes that run one background tick on demand are registered.
type TestTickTriggers struct{ Enabled bool }

// App is the assembled server.
type App struct {
	supervisor *supervisor.Supervisor
	state      *supervisor.State
	watcher    *events.Watcher
	updates    *selfupdate.Manager
	pruner     *usage.Pruner
	writer     *usage.Writer
}

// NewApp wraps the supervisor, the runtime state it maintains, the watcher of the state outside the database, the
// update of the build, and the pruner and the background writer of the usage rows.
func NewApp(supervisorInstance *supervisor.Supervisor, state *supervisor.State, watcher *events.Watcher, updates *selfupdate.Manager, pruner *usage.Pruner, writer *usage.Writer) *App {
	return &App{supervisor: supervisorInstance, state: state, watcher: watcher, updates: updates, pruner: pruner, writer: writer}
}

// Updates is the update of the build; the tray enables it.
func (app *App) Updates() *selfupdate.Manager { return app.updates }

// State is the runtime state: the mode and the address the console is served at.
func (app *App) State() *supervisor.State { return app.state }

// Run serves until ctx ends or the running mode cannot start.
func (app *App) Run(ctx context.Context) error {
	ticker := time.NewTicker(events.WatchInterval)
	defer ticker.Stop()
	watchCtx, stopWatching := context.WithCancel(ctx)
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		app.watcher.Run(watchCtx, ticker.C)
	}()
	pruning := make(chan struct{})
	go func() {
		defer close(pruning)
		app.pruner.Run(watchCtx)
	}()
	writing := make(chan struct{})
	go func() {
		defer close(writing)
		app.writer.Run(watchCtx)
	}()
	defer func() {
		stopWatching()
		<-watching
		<-pruning
		<-writing
	}()
	return app.supervisor.Run(ctx)
}

// provideOutput returns where the setup-mode URL is written.
func provideOutput() io.Writer { return os.Stdout }

// provideSupervisor builds the supervisor from its collaborators.
func provideSupervisor(dependencies supervisor.Dependencies) *supervisor.Supervisor {
	return supervisor.New(dependencies)
}
