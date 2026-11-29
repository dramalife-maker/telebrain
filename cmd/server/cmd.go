// Package servercmd starts the telebrain server in the foreground or as the Windows tray resident app.
package servercmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"telebrain/domain/userclient"
	"telebrain/environment"
	"telebrain/services/desktop"
	userclientservice "telebrain/services/userclient"

	"github.com/spf13/cobra"
)

const (
	defaultDBPath = "telebrain.db"
	// shutdownTimeout bounds how long the foreground and the tray exit wait for the server to stop.
	shutdownTimeout = 30 * time.Second
)

// Command starts the server; its flags and arguments are also accepted by the root command.
var Command = &cobra.Command{
	Use:   "server [db]",
	Short: "start the server in the foreground",
	Args:  cobra.MaximumNArgs(1),
	RunE:  Run,
}

// startupHost is the machine Run resolves the startup on.
var startupHost = systemHost

// shownError is an error that an error dialog has already told the operator about.
type shownError struct{ err error }

func (shown shownError) Error() string { return shown.err.Error() }

func (shown shownError) Unwrap() error { return shown.err }

// ReportExit shows why a tray launch ends with err, unless a dialog already has. arguments is the raw command line,
// which cobra can reject before it has parsed the flags. Outside Windows there is no dialog.
func ReportExit(arguments []string, err error) {
	var shown shownError
	if err == nil || errors.As(err, &shown) || !trayLaunch(arguments, defaultTray) {
		return
	}
	_ = failTray(err)
}

// Run starts the server with the optional db path argument; in the tray mode (--tray, or the tray build without a flag)
// it runs as the tray resident app, otherwise it stops on SIGINT or SIGTERM.
func Run(command *cobra.Command, arguments []string) error {
	flagValue, _ := command.Flags().GetBool(trayFlagName)
	isTray := trayRequested(flagValue, command.Flags().Changed(trayFlagName), defaultTray)
	selected, err := resolveStartup(isTray, arguments, startupHost())
	if err != nil {
		if isTray {
			return failTray(err)
		}
		return err
	}
	if selected.Tray {
		return runTray(ensureContext(command), selected)
	}
	return runForeground(ensureContext(command), environment.Options{DBPath: selected.DBPath})
}

// runForeground serves until SIGINT or SIGTERM, then stops through the same shutdown as the tray exit.
func runForeground(parent context.Context, options environment.Options) error {
	useLogWriter(os.Stdout)
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	lifecycle := desktop.StartLifecycle(ctx, func(runCtx context.Context) error { return serve(runCtx, options) })
	select {
	case <-lifecycle.Done():
		return lifecycle.Err()
	case <-ctx.Done():
		return lifecycle.Shutdown(shutdownTimeout)
	}
}

// serve assembles the server and runs it until ctx ends.
func serve(ctx context.Context, options environment.Options) error {
	app, cleanup, err := assemble(ctx, options)
	if err != nil {
		return err
	}
	defer cleanup()
	return app.Run(ctx)
}

// assemble opens the database and builds the server; cleanup releases what it holds.
func assemble(ctx context.Context, options environment.Options) (*App, func(), error) {
	telegramBaseURL, err := resolveTelegramBaseURL()
	if err != nil {
		return nil, nil, err
	}
	inboxFeed, err := environment.ResolveInboxTestFeedURL(os.Getenv)
	if err != nil {
		return nil, nil, err
	}
	tickTriggers := environment.ResolveTestTickTriggers(os.Getenv)
	if tickTriggers {
		slog.Warn(environment.EnvTestTickTriggers + " 開啟測試用 tick 觸發路由")
	}
	adoptFormerSession(options)
	app, cleanup, err := InitializeApp(ctx, options, TelegramBaseURL(telegramBaseURL), InboxFeedURL{URL: inboxFeed}, TestTickTriggers{Enabled: tickTriggers})
	if err != nil {
		return nil, nil, fmt.Errorf("assemble server: %w", err)
	}
	return app, cleanup, nil
}

// adoptFormerSession moves a gotd session saved under the former session file name to the current name; a failure only
// means a new login is needed.
func adoptFormerSession(options environment.Options) {
	adopted, err := userclientservice.AdoptFormerSession(options.DBPath)
	switch {
	case err != nil:
		slog.Warn("could not move the session file of the user account to its current name", "error", err)
	case adopted:
		slog.Info("moved the session file of the user account to its current name", "file", userclient.SessionFileName)
	}
}

// ensureContext returns the command context, or Background when the command ran without one.
func ensureContext(command *cobra.Command) context.Context {
	if command.Context() != nil {
		return command.Context()
	}
	return context.Background()
}
