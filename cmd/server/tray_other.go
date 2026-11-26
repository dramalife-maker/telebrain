//go:build !windows

package servercmd

import (
	"context"
	"errors"
)

// failTray returns err; there is no dialog outside Windows.
func failTray(err error) error { return err }

// runTray is not available outside Windows.
func runTray(context.Context, startup) error {
	return errors.New("--tray is only supported on Windows")
}
