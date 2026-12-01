//go:build !windows

package proc

import "os/exec"

// Command builds the command that starts the agent CLI name in directory ("" is the directory of this process). Every
// agent process must be built here.
func Command(directory, name string, args ...string) (*exec.Cmd, error) {
	command := exec.Command(name, args...)
	command.Dir = directory
	return command, nil
}
