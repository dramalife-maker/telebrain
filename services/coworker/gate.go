// Package coworker answers the messages of coworker groups with sessions that reach only what the owner allowed, and
// forwards to the owner what they cannot answer (openspec/specs/coworker-bot).
package coworker

import (
	"context"
	"log/slog"
	"slices"

	domain "telebrain/domain/agent"
	"telebrain/services/brain"
	"telebrain/services/mcp"
)

// otherKind is the kind agents report for MCP tools.
const otherKind = "other"

// Gate allows the tools of mcp.CoworkerTools on the telebrain MCP server and refuses every other request.
type Gate struct {
	titles []string
	audit  brain.AuditWriter
}

var _ domain.PermissionGate = (*Gate)(nil)

// NewGate creates the gate; audit may be nil.
func NewGate(audit brain.AuditWriter) *Gate {
	var titles []string
	for _, tool := range mcp.CoworkerTools() {
		titles = append(titles, "mcp__"+mcp.ServerName+"__"+tool, mcp.ServerName+": "+tool)
	}
	return &Gate{titles: titles, audit: audit}
}

// Allow implements domain.PermissionGate.
func (gate *Gate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	if ask.Kind == otherKind && !ask.AsksUser && (ask.MCPServer == "" || ask.MCPServer == mcp.ServerName) && slices.Contains(gate.titles, ask.Title) {
		return true
	}
	slog.WarnContext(ctx, "a coworker session was refused a tool", "kind", ask.Kind, "title", ask.Title)
	brain.RecordRefusal(ctx, gate.audit, ask)
	return false
}
