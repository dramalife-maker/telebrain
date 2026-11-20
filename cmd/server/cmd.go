// Package servercmd starts the telebrain server in the foreground.
package servercmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"telebrain/environment"

	"github.com/spf13/cobra"
)

const defaultDBPath = "telebrain.db"

// Command starts the server; its flags and arguments are also accepted by the root command.
var Command = &cobra.Command{
	Use:   "server [db]",
	Short: "start the server in the foreground",
	Args:  cobra.MaximumNArgs(1),
	RunE:  Run,
}

// Run starts the server with the optional db path argument and stops on SIGINT or SIGTERM.
func Run(command *cobra.Command, arguments []string) error {
	// 1. 解析啟動選項
	options := environment.Options{DBPath: defaultDBPath}
	if len(arguments) > 0 {
		options.DBPath = arguments[0]
	}
	telegramBaseURL, err := initialize()
	if err != nil {
		return err
	}

	// 2. 以訊號結束的 context
	ctx, stop := signal.NotifyContext(ensureContext(command), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 3. 組裝並執行
	app, cleanup, err := InitializeApp(ctx, options, TelegramBaseURL(telegramBaseURL))
	if err != nil {
		return fmt.Errorf("assemble server: %w", err)
	}
	defer cleanup()
	return app.Run(ctx)
}

// ensureContext returns the command context, or Background when the command ran without one.
func ensureContext(command *cobra.Command) context.Context {
	if command.Context() != nil {
		return command.Context()
	}
	return context.Background()
}
