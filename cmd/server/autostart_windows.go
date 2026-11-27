//go:build windows

package servercmd

import (
	"fmt"
	"os"

	onboardingdomain "telebrain/domain/onboarding"
	"telebrain/services/desktop"
)

// provideAutoStartReader reads the login entry the tray menu writes.
func provideAutoStartReader() (onboardingdomain.AutoStartReader, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find the executable: %w", err)
	}
	return desktop.NewAutoStart(desktop.NewRunKey(desktop.RunKeyPath), executable), nil
}
