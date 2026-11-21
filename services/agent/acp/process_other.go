//go:build !windows

package acp

import (
	"os/exec"
	"syscall"
)

// configureProcess starts command in its own process group.
func configureProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// terminateTree ends the process group of command; a process that is already gone is not an error.
func terminateTree(command *exec.Cmd) {
	if command.Process == nil {
		return
	}
	if err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL); err != nil {
		_ = command.Process.Kill()
	}
}

func resolveCommand(command string) string { return command }
