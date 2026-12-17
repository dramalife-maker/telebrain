package usage

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"telebrain/domain/usage"
)

const (
	// QueueSize is the most usage rows that wait for the writer.
	QueueSize = 256
	// WriteTimeout bounds the write of one usage row.
	WriteTimeout = 5 * time.Second
	// notStoredMessage is the Warn line of a usage row that is not stored.
	notStoredMessage = "ai run not stored"
)

// ErrQueueFull is the error of Record when QueueSize rows already wait.
var ErrQueueFull = errors.New("usage queue is full")

// Writer is the usage.Recorder of the AI turns: Record queues the row and returns at once, and Run stores the queued rows
// one at a time, each within WriteTimeout. When the context of Run ends, Run stores the rows still queued before it
// returns. A row whose write fails is a Warn line `ai run not stored`; nothing is retried.
type Writer struct {
	store usage.Repository
	queue chan usage.Run
}

var _ usage.Recorder = (*Writer)(nil)

// NewWriter creates the writer of store.
func NewWriter(store usage.Repository) *Writer {
	return &Writer{store: store, queue: make(chan usage.Run, QueueSize)}
}

// Record queues run; ErrQueueFull when the queue is full.
func (writer *Writer) Record(_ context.Context, run usage.Run) error {
	select {
	case writer.queue <- run:
		return nil
	default:
		return ErrQueueFull
	}
}

// Run stores the queued rows until ctx ends, then stores the rows still queued and returns.
func (writer *Writer) Run(ctx context.Context) {
	for {
		select {
		case run := <-writer.queue:
			writer.write(run)
		case <-ctx.Done():
			for {
				select {
				case run := <-writer.queue:
					writer.write(run)
				default:
					return
				}
			}
		}
	}
}

func (writer *Writer) write(run usage.Run) {
	ctx, cancel := context.WithTimeout(context.Background(), WriteTimeout)
	defer cancel()
	if err := writer.store.Record(ctx, run); err != nil {
		slog.WarnContext(ctx, notStoredMessage, "kind", run.Kind, "error", err)
	}
}
