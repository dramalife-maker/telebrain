package desktop

import (
	"errors"
	"fmt"
	"sync/atomic"
)

// ErrNotReady means the service has not told its address yet, so there is no page to open.
var ErrNotReady = errors.New("the console is not ready yet")

const (
	statusPath   = "/?view=status"
	settingsPath = "/?view=settings"
)

// Console decides which page of the console the window shows.
type Console struct {
	windows *Manager
	baseURL func() string
	inSetup func() bool
	// opened is true once the start of the service has opened the window.
	opened atomic.Bool
}

// NewConsole creates the console; baseURL is the address the service serves at, or "" before it is known, and inSetup
// says whether the service is in setup mode.
func NewConsole(windows *Manager, baseURL func() string, inSetup func() bool) *Console {
	return &Console{windows: windows, baseURL: baseURL, inSetup: inSetup}
}

// Reopen shows the window with the page it holds, so that unsaved input on it is kept. A window without a page loads
// the page of the current mode: the settings page in setup mode, the status page otherwise.
func (console *Console) Reopen() error {
	return console.windows.Reopen(func() (string, error) {
		base := console.baseURL()
		switch {
		case base == "":
			return "", ErrNotReady
		case console.inSetup():
			return base + settingsPath, nil
		default:
			return base + statusPath, nil
		}
	})
}

// OpenBrowser has launch open the status page of the running service in the system browser; the address is the one the
// service serves at now, in setup mode too. A launch that fails is the error, with the reason.
func (console *Console) OpenBrowser(launch func(url string) error) error {
	base := console.baseURL()
	if base == "" {
		return ErrNotReady
	}
	if err := launch(base + statusPath); err != nil {
		return fmt.Errorf("無法開啟瀏覽器：%w", err)
	}
	return nil
}

// SetupEntered shows the window at settingsURL; the service calls it each time it enters setup mode.
func (console *Console) SetupEntered(settingsURL string) {
	console.opened.Store(true)
	console.windows.Open(settingsURL)
}

// StartupCompleted opens the window the first time the service finishes starting; the service calls it each time. Once
// SetupEntered or an earlier call has opened the window it must not touch it: the window may be running the settings
// wizard across the restart the wizard applies.
func (console *Console) StartupCompleted() error {
	if console.opened.Swap(true) {
		return nil
	}
	return console.Reopen()
}
