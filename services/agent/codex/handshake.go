package codex

import (
	"context"
	"fmt"
	"slices"
	"time"

	"telebrain/services/agent/proc"
)

// handshakeWaitDelay bounds how long the exit of an ended codex may be held back by a process that kept its streams.
const handshakeWaitDelay = 2 * time.Second

// versionFlag asks the CLI for its version without starting a turn.
const versionFlag = "--version"

// Handshake runs "<command> <args> --version" in directory and ends the whole process tree, also when ctx ends first.
// It starts no turn; the text of a failure ends with what codex last wrote to stderr.
func (backend *Backend) Handshake(ctx context.Context, directory string) error {
	command, err := proc.Command(directory, backend.command, append(slices.Clone(backend.args), versionFlag)...)
	if err != nil {
		return fmt.Errorf("start agent %q: %w", backend.command, err)
	}
	command.Env = environment(backend.env, nil)
	command.WaitDelay = handshakeWaitDelay
	proc.Configure(command)
	diagnostics := &proc.Tail{}
	command.Stderr = diagnostics
	if err := command.Start(); err != nil {
		return fmt.Errorf("start agent %q: %w", backend.command, err)
	}
	proc.Started(command)

	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	select {
	case err := <-exited:
		proc.TerminateTree(command)
		if err != nil {
			return diagnostics.Annotate(fmt.Errorf("%s %s: %w", backend.command, versionFlag, err))
		}
		return nil
	case <-ctx.Done():
		proc.TerminateTree(command)
		<-exited
		return fmt.Errorf("%s %s: %w", backend.command, versionFlag, ctx.Err())
	}
}
