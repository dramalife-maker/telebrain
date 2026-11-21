//go:build windows

package agent

import (
	"os/exec"
	"strings"
	"syscall"
)

// createNoWindow keeps the agent process from opening a console window.
const createNoWindow = 0x08000000

func hideWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}

// resolveCommand finds the .cmd or .exe launcher of a bare command name.
func resolveCommand(command string) string {
	lower := strings.ToLower(command)
	for _, suffix := range []string{".exe", ".cmd", ".bat"} {
		if strings.HasSuffix(lower, suffix) {
			return command
		}
	}
	for _, suffix := range []string{".cmd", ".exe"} {
		if _, err := exec.LookPath(command + suffix); err == nil {
			return command + suffix
		}
	}
	return command
}
