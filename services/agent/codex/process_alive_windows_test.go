//go:build windows

package codex_test

import (
	"os/exec"
	"strconv"
	"strings"
)

// processAlive reports whether a process with pid is running.
func processAlive(pid int) bool {
	output, err := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/NH", "/FO", "CSV").Output()
	return err == nil && strings.Contains(string(output), `"`+strconv.Itoa(pid)+`"`)
}
