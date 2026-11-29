package desktop

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"pkg/rdbms"
)

// ErrShutdownTimeout means the service did not stop within the time it was given.
var ErrShutdownTimeout = errors.New("the service did not stop in time")

// Lifecycle runs the server in the background. The tray exit item and Ctrl+C in the foreground both stop it with Shutdown.
type Lifecycle struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

// StartLifecycle runs run until it returns or parent ends; run gets a context that Shutdown cancels. A service that
// was asked to stop, by Shutdown or by the end of parent, and returns only that cancellation has stopped normally: it
// ends without an error, also while it was still starting.
func StartLifecycle(parent context.Context, run func(context.Context) error) *Lifecycle {
	ctx, cancel := context.WithCancel(parent)
	lifecycle := &Lifecycle{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(lifecycle.done)
		defer cancel()
		err := run(ctx)
		if isRequestedStop(ctx, err) {
			slog.Info("the server stopped as asked", "interrupted", err)
			err = nil
		}
		lifecycle.err = err
	}()
	return lifecycle
}

// isRequestedStop reports whether err only says that ctx, which the service ran with, was canceled. A signal context
// puts its own cause, not context.Canceled, into the errors of the requests it interrupts, and a database statement
// that was running reports that it was interrupted.
func isRequestedStop(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() == nil {
		return false
	}
	return errors.Is(err, context.Canceled) || errors.Is(err, context.Cause(ctx)) || rdbms.IsInterrupted(err)
}

// Done is closed when the service has returned.
func (lifecycle *Lifecycle) Done() <-chan struct{} { return lifecycle.done }

// Err is the error the service returned; it is only meaningful once Done is closed.
func (lifecycle *Lifecycle) Err() error { return lifecycle.err }

// Shutdown asks the service to stop and waits up to timeout for it to return. It returns what the service returned,
// or ErrShutdownTimeout when it was still running at the timeout.
func (lifecycle *Lifecycle) Shutdown(timeout time.Duration) error {
	lifecycle.cancel()
	select {
	case <-lifecycle.done:
		return lifecycle.err
	case <-time.After(timeout):
		return ErrShutdownTimeout
	}
}
