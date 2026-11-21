//go:build !windows

package agent

import "os/exec"

func hideWindow(*exec.Cmd) {}

func resolveCommand(command string) string { return command }
