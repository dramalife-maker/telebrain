package scheduler

import (
	"context"
	"log/slog"
	"strings"

	domain "telebrain/domain/agent"
	"telebrain/domain/permission"
	"telebrain/services/brain"
)

// webTitles are the read-only web tools a schedule may use besides the tools of the MCP server.
var webTitles = []string{"Fetching web content", "Searching the web"}

type titleSet map[string]struct{}

func newTitleSet(titles []string) titleSet {
	set := make(titleSet, len(titles)+len(webTitles))
	for _, title := range append(append([]string(nil), titles...), webTitles...) {
		set[title] = struct{}{}
	}
	return set
}

// RunRules are the rules of an agent in its home: the permission gate of its conversation sessions, and whether it may
// write any project. *brain.HomeGate implements it.
type RunRules interface {
	domain.PermissionGate
	MayRunCommands(ctx context.Context) bool
}

// gate decides the permission requests of a run nobody is online to be asked in. The listed tools are allowed by title,
// unless the request carries a command. Every
// other request has to pass the rules of the home (a file change stays in the home and the writable projects, a question
// and a switch of the mode are refused); after that a read is allowed, a command only for an agent that may write some
// project, and of the tools that report no kind only the ones claude-agent-acp needs to reach the listed tools and the
// skills of the home. Anything else, an MCP tool that is not listed included, is refused.
type gate struct {
	allowed titleSet
	rules   RunRules
	audit   AuditWriter
}

var _ domain.PermissionGate = (*gate)(nil)

// Allow implements domain.PermissionGate.
func (restriction *gate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	// the title of a shell request is the command itself, so a request that carries a command is never one of the tools
	if _, isAllowed := restriction.allowed[ask.Title]; isAllowed && ask.Command == "" {
		slog.InfoContext(ctx, "a schedule calls an allowed tool", "title", ask.Title)
		return true
	}
	if !restriction.rules.Allow(ctx, ask) {
		return false
	}
	if brain.ChangesFiles(ask) {
		return true
	}
	var isAllowed bool
	switch ask.Kind {
	case "execute":
		isAllowed = restriction.rules.MayRunCommands(ctx)
	case "", "other":
		isAllowed = isHarnessTool(ask.Title)
	default:
		isAllowed = permission.ActionOf(ask.Kind) == permission.Read
	}
	if !isAllowed {
		slog.WarnContext(ctx, "a schedule asked beyond its permission, refused", "kind", ask.Kind, "title", ask.Title)
		brain.RecordRefusal(ctx, restriction.audit, ask)
	}
	return isAllowed
}

// isHarnessTool tells whether title is ToolSearch or Skill of claude-agent-acp.
func isHarnessTool(title string) bool {
	return title == "ToolSearch" || title == "Load skill" || strings.HasPrefix(title, "Load skill: ")
}
