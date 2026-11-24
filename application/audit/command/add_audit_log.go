// Package command holds the audit log write use cases.
package command

import (
	"context"
	"errors"
	"strings"
	"time"

	"telebrain/domain/audit"
)

// AddAuditLog appends a line to the audit log.
type AddAuditLog struct {
	repository audit.Repository
	now        func() time.Time
}

// NewAddAuditLog creates the command; now is time.Now in production.
func NewAddAuditLog(repository audit.Repository, now func() time.Time) *AddAuditLog {
	return &AddAuditLog{repository: repository, now: now}
}

// Handle writes the line; a blank line is refused.
func (command *AddAuditLog) Handle(ctx context.Context, content string) error {
	if strings.TrimSpace(content) == "" {
		return errors.New("audit log line must not be blank")
	}
	return command.repository.Add(ctx, content, command.now())
}

// TrimAuditLog keeps the audit log from growing without bound.
type TrimAuditLog struct {
	repository audit.Repository
}

// NewTrimAuditLog creates the command.
func NewTrimAuditLog(repository audit.Repository) *TrimAuditLog {
	return &TrimAuditLog{repository: repository}
}

// MaxAuditLines is how many of the newest audit log lines are kept.
const MaxAuditLines = 10000

// Handle removes every line but the newest MaxAuditLines and returns how many it removed.
func (command *TrimAuditLog) Handle(ctx context.Context) (int64, error) {
	return command.repository.Trim(ctx, MaxAuditLines)
}
