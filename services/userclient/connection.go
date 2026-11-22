package userclient

import (
	"context"
	"errors"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
)

// errConnectionClosed is a gotd client that stopped without an error of its own.
var errConnectionClosed = errors.New("telegram connection closed")

// connection runs a gotd client in the background: telegram.Client.Run blocks for the life of the connection, while a
// login or a receive spans many calls.
type connection struct {
	cancel context.CancelFunc
	ready  chan struct{}
	done   chan struct{}
	err    error
}

// dial starts the client and runs body once it is connected. The client lives until close, not until ctx ends.
func dial(ctx context.Context, client *telegram.Client, body func(ctx context.Context) error) *connection {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	link := &connection{cancel: cancel, ready: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(link.done)
		link.err = client.Run(runCtx, func(ctx context.Context) error {
			close(link.ready)
			return body(ctx)
		})
	}()
	return link
}

// await blocks until the client is connected, it stopped, or ctx ends.
func (link *connection) await(ctx context.Context) error {
	select {
	case <-link.ready:
		return nil
	case <-link.done:
		return link.failure()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// failure is why the client stopped.
func (link *connection) failure() error {
	if link.err != nil && !errors.Is(link.err, context.Canceled) {
		return link.err
	}
	return errConnectionClosed
}

// close stops the client and waits for it.
func (link *connection) close() {
	link.cancel()
	<-link.done
}

// idle keeps a login connection open until it is closed.
func idle(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// sessionStorage is the session file of the user account.
func sessionStorage(path string) *session.FileStorage { return &session.FileStorage{Path: path} }
