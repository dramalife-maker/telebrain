//go:build !windows

package servercmd

import (
	"context"
	"errors"
)

// runTray is not available outside Windows.
func runTray(context.Context, startup) error {
	return errors.New("--tray is only supported on Windows")
}
