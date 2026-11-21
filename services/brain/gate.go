package brain

import (
	"context"
	"log/slog"

	domain "telebrain/domain/agent"
)

// ToolGate lets the brain call the listed MCP tools and run any tool that is not an MCP tool; every other
// MCP-kind request is refused.
type ToolGate struct {
	allowedTitles map[string]struct{}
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
	return false
}
