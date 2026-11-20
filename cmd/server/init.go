package servercmd

import (
	"log/slog"
	"os"

	"telebrain/environment"
)

// initialize configures logging and resolves the Telegram Bot API base URL.
func initialize() (string, error) {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return environment.ResolveTelegramAPIBase(os.Getenv)
}
