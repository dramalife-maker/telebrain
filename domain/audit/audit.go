// Package audit holds the audit log: a line for every request an agent made beyond its permission.
package audit

import (
	"context"
	"time"
)

// Repository stores audit log lines.
type Repository interface {
	// Add appends a line stamped with at.
	Add(ctx context.Context, content string, at time.Time) error
	// Recent returns up to limit lines, the oldest of them first.
	Recent(ctx context.Context, limit int) ([]string, error)
	// Trim removes every line but the keep newest and returns how many it removed.
	Trim(ctx context.Context, keep int) (int64, error)
}
