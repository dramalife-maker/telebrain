// Package assets embeds the application icons.
package assets

import (
	_ "embed"
	"errors"
)

//go:embed icon.ico
var trayIcon []byte

// TrayIcon is the octopus icon of the system tray; it fails when the embedded icon is missing.
func TrayIcon() ([]byte, error) {
	if len(trayIcon) == 0 {
		return nil, errors.New("tray icon is missing")
	}
	return trayIcon, nil
}
