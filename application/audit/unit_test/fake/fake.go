// Package fake holds an in-memory audit log for tests.
package fake

import (
	"context"
	"sync"
	"time"

	"telebrain/domain/audit"
)

// Log is an in-memory audit.Repository.
type Log struct {
	mutex sync.Mutex
	lines []string
	// FailWith makes every write fail with this error when set.
	FailWith error
}

var _ audit.Repository = (*Log)(nil)

// NewLog creates an empty log.
func NewLog() *Log { return &Log{} }

// Add implements audit.Repository.
func (log *Log) Add(_ context.Context, content string, _ time.Time) error {
	if log.FailWith != nil {
		return log.FailWith
	}
	log.mutex.Lock()
	defer log.mutex.Unlock()
	log.lines = append(log.lines, content)
	return nil
}

// Trim implements audit.Repository.
func (log *Log) Trim(_ context.Context, keep int) (int64, error) {
	if log.FailWith != nil {
		return 0, log.FailWith
	}
	log.mutex.Lock()
	defer log.mutex.Unlock()
	removed := max(len(log.lines)-keep, 0)
	log.lines = log.lines[removed:]
	return int64(removed), nil
}

// Recent implements audit.Repository.
func (log *Log) Recent(_ context.Context, limit int) ([]string, error) {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	start := max(len(log.lines)-limit, 0)
	return append([]string(nil), log.lines[start:]...), nil
}
