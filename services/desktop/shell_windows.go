//go:build windows

package desktop

import (
	"errors"
	"net/http"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

const (
	appName       = "telebrain"
	windowName    = "telebrain"
	windowWidth   = 960
	windowHeight  = 720
	windowMinWide = 800
	windowMinHigh = 600

	openWindowLabel  = "開啟視窗"
	openBrowserLabel = "在瀏覽器開啟"
	autoStartLabel   = "登入時自動啟動"
	exitLabel        = "結束"
)

// ShellOptions are what the tray reports to and asks of the rest of the program.
type ShellOptions struct {
	// Icon is the tray icon; the shell is not created without one.
	Icon []byte
	// UserDataPath is where WebView2 keeps its data.
	UserDataPath string
	// AutoStart is the initial state of the auto-start item.
	AutoStart bool
	// ToggleAutoStart applies the new state of the auto-start item; an error puts the item back.
	ToggleAutoStart func(enabled bool) error
	// OpenWindow runs on a left click and for the open-window item.
	OpenWindow func()
	// OpenBrowser runs for the open-in-browser item.
	OpenBrowser func()
	// Exit runs for the exit item.
	Exit func()
	// ReportError tells the operator that an action failed.
	ReportError func(message string)
}

// Shell is the Wails application: the system tray and the one window.
type Shell struct {
	app     *application.App
	windows *Manager
	// started is closed once the application loop can show windows.
	started chan struct{}
}

// NewShell creates the tray and its menu; the window is created on the first Open.
func NewShell(options ShellOptions) (*Shell, error) {
	if len(options.Icon) == 0 {
		return nil, errors.New("tray icon is missing")
	}
	app := application.New(application.Options{
		Name:        appName,
		Description: appName,
		Assets:      application.AssetOptions{Handler: http.NotFoundHandler()},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           options.UserDataPath,
		},
	})
	shell := &Shell{app: app, started: make(chan struct{})}
	shell.windows = NewManager(shell.newWindow)
	var once sync.Once
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		once.Do(func() { close(shell.started) })
	})

	menu := app.NewMenu()
	menu.Add(openWindowLabel).OnClick(func(*application.Context) { options.OpenWindow() })
	menu.Add(openBrowserLabel).OnClick(func(*application.Context) { options.OpenBrowser() })
	menu.AddCheckbox(autoStartLabel, options.AutoStart).OnClick(func(clicked *application.Context) {
		item := clicked.ClickedMenuItem()
		if err := options.ToggleAutoStart(item.Checked()); err != nil {
			item.SetChecked(!item.Checked())
			options.ReportError(err.Error())
		}
	})
	menu.Add(exitLabel).OnClick(func(*application.Context) { options.Exit() })

	tray := app.SystemTray.New()
	tray.SetIcon(options.Icon)
	tray.SetTooltip(appName)
	tray.SetMenu(menu)
	tray.OnClick(options.OpenWindow)
	return shell, nil
}

// Windows is the manager of the one window.
func (shell *Shell) Windows() *Manager { return shell.windows }

// Updater is the updater of the application.
func (shell *Shell) Updater() *updater.Updater { return shell.app.Updater }

// Started is closed once Run can show windows; a window shown before that stays hidden.
func (shell *Shell) Started() <-chan struct{} { return shell.started }

// Run runs the application loop on the calling thread until Quit.
func (shell *Shell) Run() error { return shell.app.Run() }

// Quit ends the application loop.
func (shell *Shell) Quit() { shell.app.Quit() }

// newWindow creates the single window, hidden until the manager shows it; closing it only hides it. The options must
// not set a maximised StartState: Wails then makes the window visible without Show and its web view stays hidden.
func (shell *Shell) newWindow(url string) Window {
	window := shell.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      windowName,
		Title:     windowName,
		URL:       url,
		Width:     windowWidth,
		Height:    windowHeight,
		MinWidth:  windowMinWide,
		MinHeight: windowMinHigh,
		Hidden:    true,
	})
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		window.Hide()
		event.Cancel()
	})
	return nativeWindow{window: window}
}

// nativeWindow adapts a Wails window to Window.
type nativeWindow struct {
	window *application.WebviewWindow
}

func (native nativeWindow) Show()               { native.window.Show() }
func (native nativeWindow) Hide()               { native.window.Hide() }
func (native nativeWindow) Maximize()           { native.window.UnMinimise(); native.window.Maximise() }
func (native nativeWindow) Focus()              { native.window.Focus() }
func (native nativeWindow) Navigate(url string) { native.window.SetURL(url) }
func (native nativeWindow) IsVisible() bool     { return native.window.IsVisible() }
