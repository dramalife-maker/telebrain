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
