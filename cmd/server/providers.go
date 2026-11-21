package servercmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"telebrain/cmd/rdbms/migrate"
	eventsctrl "telebrain/controllers/events"
	settingsdomain "telebrain/domain/settings"
	"telebrain/environment"
	"telebrain/routers"
	"telebrain/services/conversation"
	"telebrain/services/events"
	"telebrain/services/supervisor"

	"pkg/rdbms"

	"gorm.io/gorm"
)

// provideDatabase opens the SQLite file, applies the schema and returns the close function.
func provideDatabase(ctx context.Context, options environment.Options) (*gorm.DB, func(), error) {
	db, err := rdbms.Open(ctx, options.DBPath)
	if err != nil {
		return nil, nil, err
	}
	if err := migrate.Run(ctx, db, os.Stdout); err != nil {
		_ = rdbms.Close(db)
		return nil, nil, fmt.Errorf("migrate %s: %w", options.DBPath, err)
	}
	return db, func() { _ = rdbms.Close(db) }, nil
}

func provideSupervisorDependencies(
	repository settingsdomain.Repository,
	state *supervisor.State,
	gate *supervisor.ApplyGate,
	console *routers.Console,
	conversationService supervisor.Conversation,
	telegramBaseURL TelegramBaseURL,
	output io.Writer,
) supervisor.Dependencies {
	return supervisor.Dependencies{
		Repository:      repository,
		State:           state,
		Gate:            gate,
		Console:         console,
		Conversation:    conversationService,
		TelegramBaseURL: string(telegramBaseURL),
		Output:          output,
	}
}

// provideClock returns the wall clock the todo use cases read the time from.
func provideClock() func() time.Time { return time.Now }

// provideEventHub creates the change-event hub with its default coalescing window and stops it on cleanup.
func provideEventHub() (*events.Hub, func()) {
	hub := events.NewHub(events.Options{})
	return hub, hub.Close
}

// provideEventsController creates the event stream controller with its default heartbeat.
func provideEventsController(hub *events.Hub) *eventsctrl.Controller {
	return eventsctrl.NewController(hub)
}

const brainWorkdirName = ".brain"

// provideBrainWorkdir creates the empty directory next to the database that agent sessions run in.
func provideBrainWorkdir(options environment.Options) (conversation.Workdir, error) {
	database, err := filepath.Abs(options.DBPath)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", options.DBPath, err)
	}
	directory := filepath.Join(filepath.Dir(database), brainWorkdirName)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return "", fmt.Errorf("create the brain working directory: %w", err)
	}
	return conversation.Workdir(directory), nil
}
