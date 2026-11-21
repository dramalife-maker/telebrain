//go:build windows

package acp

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

// configureProcess starts command in a new process group without a console window.
func configureProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow | createNewProcessGroup}
}

// terminateTree ends the process of command and all of its child processes; a process that is already gone is not an error.
func terminateTree(command *exec.Cmd) {
	if command.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(command.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := kill.Run(); err != nil {
		_ = command.Process.Kill()
	}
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
