//go:build windows

package desktop

import (
	"fmt"
	"os/exec"
)

// LaunchBrowser opens url in the default browser of the user.
func LaunchBrowser(url string) error {
	command := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	if err := command.Start(); err != nil {
		return fmt.Errorf("start the browser: %w", err)
	}
	return command.Process.Release()
}
