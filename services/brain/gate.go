package brain

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	domain "telebrain/domain/agent"
	"telebrain/domain/project"
)

// ToolGate is the gate of a session whose agent cannot be told to ask before every tool: it lets the brain call the listed MCP tools and run any tool that is not an MCP tool; every other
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
	RecordRefusal(ctx, gate.audit, ask)
	return false
}

// RecordRefusal writes the audit log line of a refused request; a failed write is only logged.
func RecordRefusal(ctx context.Context, audit AuditWriter, ask domain.PermissionAsk) {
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

// HomeGate decides the permission requests of a conversation session whose agent asks before every tool. A file edit
// is allowed only when every file it names is inside the home of the agent or inside an accessible, enabled, writable
// project, links followed. A question for the user and a switch of the session mode (entering or leaving plan mode) are
// refused: a turn has no prompt to answer them. Every other request is allowed. A shell command names no file, so a
// read-only project does not hold it back. Every refused request is recorded in the audit log.
type HomeGate struct {
	home       string
	accessible []int64
	projects   ProjectLister
	audit      AuditWriter
}

var _ domain.PermissionGate = (*HomeGate)(nil)

// NewHomeGate creates the gate of a session in home whose agent may access the projects with the ids; projects and
// audit may be nil.
func NewHomeGate(home string, accessible []int64, projects ProjectLister, audit AuditWriter) *HomeGate {
	return &HomeGate{home: home, accessible: accessible, projects: projects, audit: audit}
}

// notebookTool is the title claude-agent-acp gives its notebook editor, whose kind is "other".
const notebookTool = "NotebookEdit"

// switchModeKind is the kind of ExitPlanMode and EnterPlanMode.
const switchModeKind = "switchmode"

// ChangesFiles tells whether ask edits, removes or moves files.
func ChangesFiles(ask domain.PermissionAsk) bool {
	return isEdit(ask) || ask.Kind == "delete" || ask.Kind == "move"
}

func isEdit(ask domain.PermissionAsk) bool {
	return ask.Kind == "edit" || ask.Kind == otherKind && ask.Title == notebookTool
}

// MayRunCommands tells whether the agent may access an enabled, writable project; a list that cannot be read answers
// no.
func (gate *HomeGate) MayRunCommands(ctx context.Context) bool {
	return len(gate.writableProjects(ctx)) > 0
}

// writableProjects are the folders of the accessible, enabled, writable projects, read at every call.
func (gate *HomeGate) writableProjects(ctx context.Context) []string {
	if gate.projects == nil {
		return nil
	}
	listed, err := gate.projects.Handle(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not list the projects for a permission request", "error", err)
	}
	var folders []string
	for _, candidate := range listed {
		if candidate.Enabled && candidate.Writable && slices.Contains(gate.accessible, candidate.ID) {
			folders = append(folders, candidate.Path)
		}
	}
	return folders
}

// Allow implements domain.PermissionGate.
func (gate *HomeGate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	if ask.AsksUser || ask.Kind == switchModeKind {
		slog.WarnContext(ctx, "refused a request that needs an interactive prompt", "kind", ask.Kind, "title", ask.Title)
		RecordRefusal(ctx, gate.audit, ask)
		return false
	}
	if !ChangesFiles(ask) {
		return true
	}
	// the content of an edit may look like a path; a removal or a move must have no field that could name another file
	if len(ask.Paths) > 0 && !ask.TargetsMalformed && (isEdit(ask) || !ask.PathsUnsafe) && gate.holds(ctx, ask.Paths) {
		return true
	}
	slog.WarnContext(ctx, "refused a file edit outside the home and the writable projects", "kind", ask.Kind, "title", ask.Title)
	RecordRefusal(ctx, gate.audit, ask)
	return false
}

// holds reports whether every path is inside a folder the session may write. A relative path starts at the home.
func (gate *HomeGate) holds(ctx context.Context, paths []string) bool {
	roots := gate.writableRoots(ctx)
	for _, path := range paths {
		if strings.HasPrefix(path, "~") {
			return false
		}
		if !filepath.IsAbs(path) {
			path = gate.home + string(filepath.Separator) + path
		}
		target, ok := project.RealPath(path)
		if !ok || !slices.ContainsFunc(roots, func(root string) bool { return isInside(root, target) }) {
			return false
		}
	}
	return true
}

// writableRoots are the real paths of the home and of the writable projects, read at every ask so that a change of a
// project counts at once. A list that cannot be read leaves the home.
func (gate *HomeGate) writableRoots(ctx context.Context) []string {
	folders := append([]string{gate.home}, gate.writableProjects(ctx)...)
	roots := make([]string, 0, len(folders))
	for _, folder := range folders {
		if root, ok := project.RealPath(folder); ok && root != "" {
			roots = append(roots, root)
		}
	}
	return roots
}

// isInside tells whether path is root or below it.
func isInside(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(relative)
}
