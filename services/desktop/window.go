// Package desktop is the system tray resident shell: the window, the logs, the auto-start entry and the single instance.
package desktop

import "sync"

// Window is the native window the console is shown in.
type Window interface {
	Show()
	Hide()
	Focus()
	Maximize()
	// Navigate loads url in the window.
	Navigate(url string)
	IsVisible() bool
}

// WindowFactory creates the one window; it loads url from the start.
type WindowFactory func(url string) Window

// Manager owns the single window: it is created on the first Open, hidden instead of closed, and reused.
type Manager struct {
	create WindowFactory

	mutex  sync.Mutex
	window Window
	url    string
}

// NewManager creates a manager that makes its window with create.
func NewManager(create WindowFactory) *Manager {
	return &Manager{create: create}
}

// Open shows the window at url, maximized and focused: the window is created the first time, navigated when url
// differs from the one it shows and shown when it is hidden.
func (manager *Manager) Open(url string) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if manager.window == nil {
		manager.window, manager.url = manager.create(url), url
	} else if manager.url != url {
		manager.window.Navigate(url)
		manager.url = url
	}
	manager.present()
}

// Reopen shows the window, maximized and focused, with the page it already holds: it neither navigates nor reloads.
// Only before the window exists does it call load, and creates the window at that url; an error of load creates
// nothing and is returned.
func (manager *Manager) Reopen(load func() (string, error)) error {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if manager.window == nil {
		url, err := load()
		if err != nil {
			return err
		}
		manager.window, manager.url = manager.create(url), url
	}
	manager.present()
	return nil
}

// present brings the existing window forward; the caller holds the mutex.
func (manager *Manager) present() {
	if !manager.window.IsVisible() {
		manager.window.Show()
	}
	manager.window.Maximize()
	manager.window.Focus()
}

// Hide hides the window; it does nothing before the first Open.
func (manager *Manager) Hide() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if manager.window != nil {
		manager.window.Hide()
	}
}
