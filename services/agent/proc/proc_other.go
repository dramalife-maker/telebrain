//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

// Configure starts command in its own process group.
func Configure(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// Started needs no step after the start: the process group made by Configure holds the whole tree.
func Started(*exec.Cmd) {}

// TerminateTree ends the process group of command; a process that is already gone is not an error.
func TerminateTree(command *exec.Cmd) {
	if command.Process == nil {
		return
	}
	if err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL); err != nil {
		_ = command.Process.Kill()
	}
}

func ResolveCommand(command string) string { return command }
