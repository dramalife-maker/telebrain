//go:build windows

package servercmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"telebrain/assets"
	"telebrain/entity"
	"telebrain/environment"
	"telebrain/services/desktop"
	"telebrain/services/desktop/selfupdate"
	"telebrain/services/supervisor"
)

const (
	dialogTitle     = "telebrain"
	notReadyMessage = "介面尚未就緒，請稍後再試。"
	// logRetainDays is how many days of daily log files the tray mode keeps.
	logRetainDays = 7
	webviewFolder = "webview"
)

// runTray runs the system tray resident mode: the server in the background, the tray icon and its window in the
// foreground. It returns when the operator exits from the tray, when the server cannot continue, or at once when
// another instance is already running.
func runTray(parent context.Context, selected startup) error {
	desktop.FreeConsole()
	logs, err := openTrayLogs(selected.DBPath)
	if err != nil {
		return failTray(err)
	}
	defer logs.Close()
	useLogWriter(logs)

	instance, err := desktop.AcquireSingleInstance(desktop.SingleInstanceName)
	if errors.Is(err, desktop.ErrAlreadyRunning) {
		return nil
	}
	if err != nil {
		return failTray(err)
	}
	defer instance.Release()
	cleanOldExecutables()

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	app, cleanup, err := assemble(ctx, environment.Options{DBPath: selected.DBPath})
	if err != nil {
		return failTray(err)
	}

	tray, err := newTray(selected.DBPath, app)
	if err != nil {
		cleanup()
		return failTray(err)
	}
	tray.openWindowOnStart(ctx, app.State(), tray.shell.Started())
	tray.start(ctx, app, cleanup)
	startUpdates(ctx, app.Updates(), tray.shell)
	go tray.showWhenAsked(tray.shell.Started(), instance.Shown())
	return tray.finish(tray.shell.Run())
}

// startUpdates lets this build update itself from the releases on GitHub and looks for them once the shell runs; a
// failure only leaves the build without updates.
func startUpdates(ctx context.Context, updates *selfupdate.Manager, shell *desktop.Shell) {
	executable, err := os.Executable()
	if err == nil {
		err = updates.Enable(shell.Updater(), selfupdate.DefaultSource(), executable)
	}
	if err != nil {
		slog.Error("the build cannot update itself", "error", err)
		return
	}
	go func() {
		select {
		case <-shell.Started():
			updates.Run(ctx, selfupdate.FirstCheckDelay, selfupdate.CheckInterval)
		case <-ctx.Done():
		}
	}()
}

// cleanOldExecutables removes what an update left beside the executable; a failure is only logged.
func cleanOldExecutables() {
	executable, err := os.Executable()
	if err == nil {
		err = selfupdate.CleanOldExecutables(executable)
	}
	if err != nil {
		slog.Warn("could not remove the executables of an earlier update", "error", err)
	}
}

// finish stops the server once the shell has ended with runErr and returns why tray mode failed, or nil. The result
// counts as shown when the server ended on its own, because the watch of the server reports that.
func (tray *tray) finish(runErr error) error {
	shutdownErr := tray.shutdown()
	cause := tray.failure()
	err := errors.Join(runErr, cause, shutdownErr)
	if cause != nil {
		return shownError{err}
	}
	return err
}

// showDialog shows the operator a modal message box.
var showDialog = desktop.ShowMessage

// failTray tells the operator that tray mode cannot go on and returns err so the process exits with a non-zero code.
func failTray(err error) error {
	slog.Error("tray mode cannot start", "error", err)
	showDialog(dialogTitle, err.Error(), true)
	return shownError{err}
}

// openTrayLogs opens today's log file beside the database and removes the log files that have expired.
func openTrayLogs(dbPath string) (*desktop.DailyLog, error) {
	directory := environment.LogsDirectory(dbPath)
	logs, err := desktop.OpenDailyLog(directory, time.Now)
	if err != nil {
		return nil, err
	}
	if _, err := desktop.PurgeOldLogs(directory, time.Now(), logRetainDays); err != nil {
		slog.Warn("could not remove the expired log files", "error", err)
	}
	return logs, nil
}

// tray ties the Wails shell to the server's lifecycle.
type tray struct {
	shell     *desktop.Shell
	console   *desktop.Console
	autoStart *desktop.AutoStart

	lifecycle *desktop.Lifecycle
	exiting   atomic.Bool
	cause     atomic.Pointer[error]
	// report shows an error to the operator and quit ends the shell.
	report func(message string)
	quit   func()
	// watched is closed once the watch of the server's end has returned.
	watched chan struct{}
}

func newTray(dbPath string, app *App) (*tray, error) {
	icon, err := assets.TrayIcon()
	if err != nil {
		return nil, err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find the executable: %w", err)
	}
	instance := &tray{autoStart: desktop.NewAutoStart(desktop.NewRunKey(desktop.RunKeyPath), executable)}
	enabled, err := instance.autoStart.Enabled()
	if err != nil {
		slog.Warn("could not read the auto-start setting", "error", err)
	}
	instance.shell, err = desktop.NewShell(desktop.ShellOptions{
		Icon:            icon,
		UserDataPath:    filepath.Join(filepath.Dir(dbPath), webviewFolder),
		AutoStart:       enabled,
		ToggleAutoStart: instance.autoStart.Set,
		OpenWindow:      func() { go instance.openWindow() },
		OpenBrowser:     func() { go instance.openBrowser() },
		Exit:            func() { go instance.exit() },
		ReportError:     func(message string) { desktop.ShowMessage(dialogTitle, message, true) },
	})
	if err != nil {
		return nil, err
	}
	instance.report = func(message string) { desktop.ShowMessage(dialogTitle, message, true) }
	instance.quit = instance.shell.Quit
	instance.console = newConsole(instance.shell.Windows(), app.State())
	return instance, nil
}

// newConsole creates the console of the window for the server in state.
func newConsole(windows *desktop.Manager, state *supervisor.State) *desktop.Console {
	return desktop.NewConsole(windows, state.BaseURL, func() bool { return state.Snapshot().Mode == entity.ModeSetup })
}

// start runs the server in the background; an unexpected end of the server ends the tray too.
func (tray *tray) start(ctx context.Context, app *App, cleanup func()) {
	tray.lifecycle = desktop.StartLifecycle(ctx, func(runCtx context.Context) error {
		defer cleanup()
		return app.Run(runCtx)
	})
	tray.watched = make(chan struct{})
	go func() {
		defer close(tray.watched)
		<-tray.lifecycle.Done()
		if tray.exiting.Load() {
			return
		}
		if err := tray.lifecycle.Err(); err != nil {
			slog.Error("the server stopped", "error", err)
			tray.cause.Store(&err)
			tray.report(err.Error())
		}
		tray.quit()
	}()
}

// showWhenAsked shows the window each time a later launch asks for it, once the shell runs.
func (tray *tray) showWhenAsked(running <-chan struct{}, requests <-chan struct{}) {
	<-running
	for range requests {
		tray.openWindow()
	}
}

func (tray *tray) openWindow() {
	if err := tray.console.Reopen(); err != nil {
		desktop.ShowMessage(dialogTitle, notReadyMessage, false)
	}
}

// openBrowser opens the console in the system browser; a service that is not ready or a browser that does not start is
// shown to the operator and the tray keeps running.
func (tray *tray) openBrowser() {
	err := tray.console.OpenBrowser(desktop.LaunchBrowser)
	switch {
	case errors.Is(err, desktop.ErrNotReady):
		desktop.ShowMessage(dialogTitle, notReadyMessage, false)
	case err != nil:
		slog.Error("could not open the browser", "error", err)
		desktop.ShowMessage(dialogTitle, err.Error(), true)
	}
}

// exit stops the server through the shutdown that Ctrl+C uses, then ends the tray.
func (tray *tray) exit() {
	if err := tray.shutdown(); err != nil {
		slog.Error("shutdown did not finish cleanly", "error", err)
	}
	tray.quit()
}

// shutdown stops the server and waits for it, bounded by the shutdown timeout.
func (tray *tray) shutdown() error {
	tray.exiting.Store(true)
	return tray.lifecycle.Shutdown(shutdownTimeout)
}

// failure is the error that ended the server on its own, if any.
func (tray *tray) failure() error {
	if cause := tray.cause.Load(); cause != nil {
		return *cause
	}
	return nil
}

// openWindowOnStart opens the window when the server enters setup mode and when it first finishes starting. running is
// closed once the shell runs; until then the window waits. It must be called before the server starts, and the server
// does not wait for the window.
func (tray *tray) openWindowOnStart(ctx context.Context, state *supervisor.State, running <-chan struct{}) {
	whenRunning := func(open func()) {
		go func() {
			select {
			case <-running:
				open()
			case <-ctx.Done():
			}
		}()
	}
	state.OnSetup(func(url string) {
		whenRunning(func() { tray.console.SetupEntered(url) })
	})
	state.OnStarted(func() {
		whenRunning(func() {
			if err := tray.console.StartupCompleted(); err != nil {
				slog.Warn("could not open the window after startup", "error", err)
			}
		})
	})
}
