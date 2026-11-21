//go:build windows

package proc

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

const (
	// createNoWindow keeps the agent process from opening a console window.
	createNoWindow = 0x08000000
	// createNewProcessGroup puts the agent process in its own process group.
	createNewProcessGroup = 0x00000200
)

// Configure starts command in a new process group without a console window.
func Configure(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow | createNewProcessGroup}
}

// TerminateTree ends the process of command and all of its child processes; a process that is already gone is not an error.
func TerminateTree(command *exec.Cmd) {
	if command.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(command.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := kill.Run(); err != nil {
		_ = command.Process.Kill()
	}
}

// ResolveCommand finds the .cmd or .exe launcher of a bare command name.
func ResolveCommand(command string) string {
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
