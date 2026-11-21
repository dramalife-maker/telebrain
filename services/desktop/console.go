package desktop

import "errors"

// ErrNotReady means the service has not told its address yet, so there is no page to open.
var ErrNotReady = errors.New("the console is not ready yet")

const statusPath = "/?view=status"

// Console decides which page of the console the window shows.
type Console struct {
	windows *Manager
	baseURL func() string
}

// NewConsole creates the console; baseURL is the address the service serves at, or "" before it is known.
func NewConsole(windows *Manager, baseURL func() string) *Console {
	return &Console{windows: windows, baseURL: baseURL}
}

// OpenStatus shows the window at the status page of the running service.
func (console *Console) OpenStatus() error {
	base := console.baseURL()
	if base == "" {
		return ErrNotReady
	}
	console.windows.Open(base + statusPath)
	return nil
}

// SetupEntered shows the window at settingsURL; the service calls it each time it enters setup mode.
func (console *Console) SetupEntered(settingsURL string) {
	console.windows.Open(settingsURL)
}
