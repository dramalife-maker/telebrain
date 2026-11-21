package servercmd

import (
	"io"
	"log/slog"
	"os"

	"telebrain/environment"
)

// useLogWriter sends the program logs to writer.
func useLogWriter(writer io.Writer) {
	slog.SetDefault(slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo})))
}

// resolveTelegramBaseURL is the Bot API base URL, the official one unless the environment replaces it.
func resolveTelegramBaseURL() (string, error) {
	return environment.ResolveTelegramAPIBase(os.Getenv)
}
