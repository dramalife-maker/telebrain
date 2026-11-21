//go:build !windows

package codex_test

import "syscall"

// processAlive reports whether a process with pid is running.
func processAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
