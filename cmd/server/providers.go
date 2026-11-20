package servercmd

import (
	"context"
	"fmt"
	"io"

	rdbmscmd "telebrain/cmd/rdbms"
	settingsdomain "telebrain/domain/settings"
	"telebrain/environment"
	"telebrain/routers"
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
	if err := rdbmscmd.Migrate(ctx, db); err != nil {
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
	telegramBaseURL TelegramBaseURL,
	output io.Writer,
) supervisor.Dependencies {
	return supervisor.Dependencies{
		Repository:      repository,
		State:           state,
		Gate:            gate,
		Console:         console,
		TelegramBaseURL: string(telegramBaseURL),
		Output:          output,
	}
}
