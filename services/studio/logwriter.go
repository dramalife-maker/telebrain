package studio

import (
	"log/slog"
	"sync"
	"time"

	"telebrain/domain/studio"
)

// Batching of the output lines: they are written every logFlushEvery, or at once when logBatchLines wait.
const (
	logFlushEvery = 400 * time.Millisecond
	logBatchLines = 50
)

// logWriter batches the output lines of the workers and sub-workers of a manager, so that a streaming worker writes one
// transaction per batch and not one per line. Lines are written in the order they were added.
type logWriter struct {
	manager *Manager

	// writing keeps one batch written at a time, in order.
	writing sync.Mutex

	mutex   sync.Mutex
	pending []studio.LogEntry
	timer   *time.Timer
}

func newLogWriter(manager *Manager) *logWriter { return &logWriter{manager: manager} }

// add queues a line; the batch is written when it is full or logFlushEvery later.
func (writer *logWriter) add(entry studio.LogEntry) {
	writer.mutex.Lock()
	writer.pending = append(writer.pending, entry)
	full := len(writer.pending) >= logBatchLines
	if !full && writer.timer == nil {
		writer.timer = time.AfterFunc(logFlushEvery, writer.flush)
	}
	writer.mutex.Unlock()
	if full {
		writer.flush()
	}
}

// flush writes every queued line in one transaction and returns once they are stored. When the batch is refused, as
// for a line of a session deleted meanwhile, the lines are written one by one and the refused ones are dropped.
func (writer *logWriter) flush() {
	writer.writing.Lock()
	defer writer.writing.Unlock()
	writer.mutex.Lock()
	batch := writer.pending
	writer.pending = nil
	if writer.timer != nil {
		writer.timer.Stop()
		writer.timer = nil
	}
	writer.mutex.Unlock()
	if len(batch) == 0 {
		return
	}
	repo, ctx := writer.manager.deps.Repo, writer.manager.store()
	if _, err := repo.AppendLogs(ctx, batch); err == nil {
		return
	}
	for _, entry := range batch {
		if _, err := repo.AppendLog(ctx, entry); err != nil {
			slog.Warn("could not keep a line of studio worker output", "session", entry.SessionID, "error", err)
		}
	}
}
