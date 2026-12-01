package acp

import (
	"context"
	"errors"
	"fmt"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/proc"
)

// handshakeWaitDelay bounds how long the exit of an ended agent may be held back by a process that kept its streams.
const handshakeWaitDelay = 2 * time.Second

// Handshake starts the agent in directory with the arguments a session would start with, completes the ACP
// initialization and ends the whole process tree. It runs no authentication step, opens no session and sends no
// prompt. ctx bounds it together with the initialization timeout; the text of a failure ends with what the agent last
// wrote to stderr.
func (backend *Backend) Handshake(ctx context.Context, directory string) error {
	command, err := proc.Command(directory, backend.command, backend.profile.SpawnArgs(backend.args, domain.ModeAuto)...)
	if err != nil {
		return fmt.Errorf("start agent %q: %w", backend.command, err)
	}
	command.Env = backend.environment()
	command.WaitDelay = handshakeWaitDelay
	proc.Configure(command)
	diagnostics := &proc.Tail{}
	command.Stderr = diagnostics
	stdin, err := command.StdinPipe()
	if err != nil {
		return fmt.Errorf("agent stdin: %w", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return fmt.Errorf("agent stdout: %w", err)
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start agent %q: %w", backend.command, err)
	}
	proc.Started(command)

	active := &session{backend: backend, command: command, stdin: stdin}
	active.conn = newConnection(stdout, stdin, active.handleRequest, active.handleNotification)
	initCtx, cancel := context.WithTimeout(ctx, backend.initTimeout)
	defer cancel()
	err = active.conn.call(initCtx, methodInitialize, initializeParams{ProtocolVersion: protocolVersion}, nil)
	active.kill()
	if err == nil {
		return nil
	}
	if errors.Is(initCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return &domain.TimeoutError{Phase: domain.PhaseInitialization, Seconds: max(1, int(backend.initTimeout.Seconds()))}
	}
	return diagnostics.Annotate(fmt.Errorf("initialize agent: %w", err))
}
