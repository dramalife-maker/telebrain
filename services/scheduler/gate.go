package scheduler

import (
	"context"
	"log/slog"
	"slices"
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

// RunRules are the rules of an agent in its home: the permission gate of its conversation sessions, whether it may
// write any project, and whether a request changes the configuration of its CLI. *brain.HomeGate implements it.
type RunRules interface {
	domain.PermissionGate
	MayRunCommands(ctx context.Context) bool
	ChangesConfiguration(ask domain.PermissionAsk) bool
}

// gate decides the permission requests of a run nobody is online to be asked in. The reserved titles are refused and the
// listed ones allowed, unless the request carries a command. Every other request has to pass the rules of the home (a
// file change stays in the home and the writable projects, a question and a switch of the mode are refused) and may not
// change the CLI configuration of the home, which a later session would act on; after that
// a read is allowed and a command only for an agent that may write some project. Of the tools that report no kind, the
// MCP tools, ToolSearch and Skill are allowed and any other built-in tool is refused.
type gate struct {
	// allowed are the titles of the tools of the run, reserved the titles of the telebrain tools only another kind of run
	// may call.
	allowed, reserved titleSet
	// attached are the names of the MCP servers the session was given.
	attached []string
	rules    RunRules
	audit    AuditWriter
}

var _ domain.PermissionGate = (*gate)(nil)

// Allow implements domain.PermissionGate.
func (restriction *gate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	// the title of a shell request is the command itself, so a request that carries a command is matched to no tool title
	if ask.Command == "" {
		if _, isReserved := restriction.reserved[ask.Title]; isReserved {
			return restriction.refuse(ctx, ask)
		}
		if _, isAllowed := restriction.allowed[ask.Title]; isAllowed {
			slog.InfoContext(ctx, "a schedule calls an allowed tool", "title", ask.Title)
			return true
		}
	}
	if !restriction.rules.Allow(ctx, ask) {
		return false
	}
	if brain.ChangesFiles(ask) {
		if restriction.rules.ChangesConfiguration(ask) {
			return restriction.refuse(ctx, ask)
		}
		return true
	}
	var isAllowed bool
	switch ask.Kind {
	case "execute":
		isAllowed = restriction.rules.MayRunCommands(ctx)
	case "", "other":
		// an MCP tool may take a command input, so the title is matched whatever the request carries
		if _, isReserved := restriction.reserved[ask.Title]; !isReserved {
			isAllowed = restriction.isMCPTool(ask) || isHarnessTool(ask.Title)
		}
	default:
		isAllowed = permission.ActionOf(ask.Kind) == permission.Read
	}
	if !isAllowed {
		return restriction.refuse(ctx, ask)
	}
	return true
}

// NewRunGate is the gate of a background session that is not run by the scheduler, with the rules of a schedule: the
// tools of titles are allowed, and the titles of followup that titles does not hold are refused. server is the name of
// the attached MCP server.
func NewRunGate(titles, followup []string, server string, rules RunRules, audit AuditWriter) domain.PermissionGate {
	allowed := newTitleSet(titles)
	return &gate{allowed: allowed, reserved: reservedFor(allowed, newTitleSet(followup)), attached: []string{server}, rules: rules, audit: audit}
}

// refuse records the refused request and answers false.
func (restriction *gate) refuse(ctx context.Context, ask domain.PermissionAsk) bool {
	slog.WarnContext(ctx, "a schedule asked beyond its permission, refused", "kind", ask.Kind, "title", ask.Title)
	brain.RecordRefusal(ctx, restriction.audit, ask)
	return false
}

// isMCPTool tells whether ask is for a tool of an MCP server: the agent names the server, the title is
// "mcp__<server>__<tool>", or the title is "<server>: <tool>" or "<server>-<tool>: <tool>" of a server the session was
// given. A title of that form alone does not tell: built-in tools may have it.
func (restriction *gate) isMCPTool(ask domain.PermissionAsk) bool {
	if ask.MCPServer != "" || strings.HasPrefix(ask.Title, "mcp__") {
		return true
	}
	prefix, tool, isPair := strings.Cut(ask.Title, ": ")
	return isPair && slices.ContainsFunc(restriction.attached, func(server string) bool {
		return prefix == server || prefix == server+"-"+tool
	})
}

// isHarnessTool tells whether title is ToolSearch or Skill of claude-agent-acp.
func isHarnessTool(title string) bool {
	return title == "ToolSearch" || title == "Load skill" || strings.HasPrefix(title, "Load skill: ")
}
