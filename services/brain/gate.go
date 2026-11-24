package brain

import (
	"context"
	"fmt"
	"log/slog"

	domain "telebrain/domain/agent"
	"telebrain/domain/permission"
	"telebrain/domain/project"
)

// ToolGate lets the brain call the listed MCP tools and run any tool that is not an MCP tool; every other
// MCP-kind request is refused.
type ToolGate struct {
	allowedTitles map[string]struct{}
	audit         AuditWriter
}

var _ domain.PermissionGate = (*ToolGate)(nil)

// NewToolGate creates a gate that allows the tool titles in allowed.
func NewToolGate(allowed []string) *ToolGate {
	titles := make(map[string]struct{}, len(allowed))
	for _, title := range allowed {
		titles[title] = struct{}{}
	}
	return &ToolGate{allowedTitles: titles}
}

// WithAudit makes the gate record every refused request in the audit log and returns the gate.
func (gate *ToolGate) WithAudit(audit AuditWriter) *ToolGate {
	gate.audit = audit
	return gate
}

// otherKind is the kind agents report for MCP tools.
const otherKind = "other"

// Allow implements domain.PermissionGate.
func (gate *ToolGate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	if _, isAllowed := gate.allowedTitles[ask.Title]; isAllowed {
		slog.InfoContext(ctx, "brain calls a tool", "title", ask.Title)
		return true
	}
	if ask.Kind != otherKind {
		slog.InfoContext(ctx, "brain runs a tool directly", "kind", ask.Kind, "title", ask.Title)
		return true
	}
	slog.WarnContext(ctx, "brain refused beyond its permission", "kind", ask.Kind, "title", ask.Title)
	recordRefusal(ctx, gate.audit, ask)
	return false
}

// recordRefusal writes the audit log line of a refused request; a failed write is only logged.
func recordRefusal(ctx context.Context, audit AuditWriter, ask domain.PermissionAsk) {
	if audit == nil {
		return
	}
	if err := audit.Handle(ctx, fmt.Sprintf("[大腦越權被拒] %s %s", ask.Kind, ask.Title)); err != nil {
		slog.WarnContext(ctx, "could not write the audit log", "error", err)
	}
}

// AuditWriter appends a line to the audit log.
type AuditWriter interface {
	Handle(ctx context.Context, content string) error
}

// ProjectGate decides the permission requests of a session bound to a project by the project's writable flag: the
// listed MCP tools are always allowed; of the others a write is refused on a read-only project, with a line in the
// audit log, and reads and commands are allowed.
type ProjectGate struct {
	target        project.Project
	allowedTitles map[string]struct{}
	audit         AuditWriter
}

var _ domain.PermissionGate = (*ProjectGate)(nil)

// NewProjectGate creates the gate of target; audit may be nil.
func NewProjectGate(target project.Project, allowed []string, audit AuditWriter) *ProjectGate {
	titles := make(map[string]struct{}, len(allowed))
	for _, title := range allowed {
		titles[title] = struct{}{}
	}
	return &ProjectGate{target: target, allowedTitles: titles, audit: audit}
}

// Allow implements domain.PermissionGate.
func (gate *ProjectGate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	if _, isAllowed := gate.allowedTitles[ask.Title]; isAllowed {
		slog.InfoContext(ctx, "brain calls a tool", "title", ask.Title)
		return true
	}
	if permission.Allows(permission.ActionOf(ask.Kind), gate.target.Writable) {
		slog.InfoContext(ctx, "brain runs a tool in a project", "project", gate.target.Name, "kind", ask.Kind, "title", ask.Title)
		return true
	}
	slog.WarnContext(ctx, "brain refused beyond the project permission", "project", gate.target.Name, "kind", ask.Kind, "title", ask.Title)
	recordRefusal(ctx, gate.audit, ask)
	return false
}
