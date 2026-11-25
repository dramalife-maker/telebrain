package userclient

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"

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

// sessionStorage is the session file of the user account. A file whose content is not a session reads as no session
// (session.ErrNotFound), with one warning that names the file and never shows its content; storing writes over it. A
// file of a newer format is returned as it is.
func sessionStorage(path string) session.Storage {
	return &readableStorage{file: &session.FileStorage{Path: path}, name: filepath.Base(path)}
}

// readableStorage is a session.Storage over a file that reads unreadable content as no session.
type readableStorage struct {
	file *session.FileStorage
	name string
	warn sync.Once
}

// LoadSession implements session.Storage.
func (storage *readableStorage) LoadSession(ctx context.Context) ([]byte, error) {
	data, err := storage.file.LoadSession(ctx)
	if err != nil || len(data) == 0 || isSessionJSON(data) {
		return data, err
	}
	storage.warn.Do(func() {
		slog.WarnContext(ctx, "the session file of the user account holds no readable session; login is required", "file", storage.name)
	})
	return nil, session.ErrNotFound
}

// StoreSession implements session.Storage.
func (storage *readableStorage) StoreSession(ctx context.Context, data []byte) error {
	return storage.file.StoreSession(ctx, data)
}

// isSessionJSON reports whether data has the shape of a gotd session file: a JSON object with an integer Version.
func isSessionJSON(data []byte) bool {
	var shape struct{ Version int }
	return json.Unmarshal(data, &shape) == nil
}
