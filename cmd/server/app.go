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
}

// NewApp wraps the supervisor, the runtime state it maintains, the watcher of the state outside the database and the
// update of the build.
func NewApp(supervisorInstance *supervisor.Supervisor, state *supervisor.State, watcher *events.Watcher, updates *selfupdate.Manager) *App {
	return &App{supervisor: supervisorInstance, state: state, watcher: watcher, updates: updates}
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
	defer func() {
		stopWatching()
		<-watching
	}()
	return app.supervisor.Run(ctx)
}

// provideOutput returns where the setup-mode URL is written.
func provideOutput() io.Writer { return os.Stdout }

// provideSupervisor builds the supervisor from its collaborators.
func provideSupervisor(dependencies supervisor.Dependencies) *supervisor.Supervisor {
	return supervisor.New(dependencies)
}
