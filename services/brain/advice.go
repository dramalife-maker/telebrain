package brain

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/inbox"
)

// AdviceDiscussion connects the brain to the discussion of inbox advice.
type AdviceDiscussion interface {
	// Resolve finds the advice a message replies to and records the message in its discussion once; found is false when
	// the message replies to no advice, or to one that is resolved.
	Resolve(ctx context.Context, message chat.IncomingMessage) (advice inbox.AdviceBatch, found bool)
	// RecordReply keeps a reply of the brain in the discussion; messageID is nil when the reply never reached Telegram.
	RecordReply(ctx context.Context, adviceID int64, text, chatID string, threadID *string, messageID *int64)
}

// adviceTurn is a turn that discusses an advice: the placeholder replies to the message that started it, the session may
// only read the project folders in roots, and the reply is recorded in the discussion.
type adviceTurn struct {
	adviceID int64
	replyTo  string
	// roots are the normalized folders of the enabled projects; nil when the session is bound to a project, whose own gate
	// then decides.
	roots []string
}

// adviceReadGate decides the requests of a session that is not bound to a project. Outside an advice discussion turn it
// is the base gate. During one, a read or a search whose paths all lie in the project folders of the turn is allowed and
// so is a tool of the brain; everything else is refused with a line in the audit log.
type adviceReadGate struct {
	base  domain.PermissionGate
	brain *Brain
	key   slotKey
}

var _ domain.PermissionGate = (*adviceReadGate)(nil)

// titleAllower is a gate that knows the tool titles it always allows.
type titleAllower interface {
	allowsTitle(title string) bool
}

func (gate *ToolGate) allowsTitle(title string) bool {
	_, isAllowed := gate.allowedTitles[title]
	return isAllowed
}

// Allow implements domain.PermissionGate.
func (gate *adviceReadGate) Allow(ctx context.Context, ask domain.PermissionAsk) bool {
	turn, active := gate.brain.adviceTurnOf(gate.key)
	if !active {
		return gate.base.Allow(ctx, ask)
	}
	if allower, isAllower := gate.base.(titleAllower); isAllower && isPlainToolCall(ask) && allower.allowsTitle(ask.Title) {
		return gate.base.Allow(ctx, ask)
	}
	if (ask.Kind == "read" || ask.Kind == "search") && pathsInsideRoots(ask, turn.roots) {
		slog.InfoContext(ctx, "advice discussion allowed a read", "advice", turn.adviceID, "kind", ask.Kind, "paths", ask.Paths)
		return true
	}
	detail := askDetail(ask)
	slog.WarnContext(ctx, "advice discussion refused the brain beyond its read access", "advice", turn.adviceID, "kind", ask.Kind, "title", ask.Title, "detail", detail)
	if audit := gate.brain.options.Audit; audit != nil {
		if err := audit.Handle(ctx, fmt.Sprintf("[大腦越權被拒] advice#%d %s %s", turn.adviceID, ask.Kind, detail)); err != nil {
			slog.WarnContext(ctx, "could not write the audit log", "error", err)
		}
	}
	return false
}

// isPlainToolCall reports whether the ask is a call of a tool of the other kind that runs no command and names no
// path; only such an ask is allowed by its title.
func isPlainToolCall(ask domain.PermissionAsk) bool {
	return ask.Kind == "other" && ask.Command == "" && len(ask.Paths) == 0 && !ask.PathsUnsafe
}

// askDetail is what an ask reaches for in an audit line: the command, else the paths, else the title.
func askDetail(ask domain.PermissionAsk) string {
	switch {
	case ask.Command != "":
		return ask.Command
	case len(ask.Paths) > 0 && !ask.PathsUnsafe:
		return strings.Join(ask.Paths, ", ")
	default:
		return ask.Title
	}
}

// pathsInsideRoots reports whether the ask names paths, all absolute and well formed, that all lie inside one of the roots.
func pathsInsideRoots(ask domain.PermissionAsk, roots []string) bool {
	if len(ask.Paths) == 0 || ask.PathsUnsafe {
		return false
	}
	for _, path := range ask.Paths {
		resolved, ok := resolvePath(path)
		if !ok || !slices.ContainsFunc(roots, func(root string) bool { return pathWithin(root, resolved) }) {
			return false
		}
	}
	return true
}

// resolvePath is the real path of an absolute path: the deepest existing ancestor is resolved through symbolic links and
// the rest follows it. A path with .. must exist.
func resolvePath(path string) (string, bool) {
	if !filepath.IsAbs(path) {
		return "", false
	}
	if slices.Contains(strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }), "..") {
		real, err := filepath.EvalSymlinks(path)
		return stripVerbatim(real), err == nil
	}
	existing, tail := filepath.Clean(path), []string(nil)
	for {
		if real, err := filepath.EvalSymlinks(existing); err == nil {
			slices.Reverse(tail)
			return filepath.Join(append([]string{stripVerbatim(real)}, tail...)...), true
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", false
		}
		tail = append(tail, filepath.Base(existing))
		existing = parent
	}
}

// stripVerbatim turns \\?\C:\x into C:\x; a UNC path stays as it is.
func stripVerbatim(path string) string {
	if rest, found := strings.CutPrefix(path, `\\?\`); found && !strings.HasPrefix(rest, `UNC\`) {
		return rest
	}
	return path
}

// pathWithin reports whether path is root or lies below it, comparing layer by layer; case does not matter on Windows.
func pathWithin(root, path string) bool {
	layers := func(text string) []string {
		parts := strings.FieldsFunc(filepath.ToSlash(text), func(r rune) bool { return r == '/' })
		if filepath.Separator == '\\' {
			for index := range parts {
				parts[index] = strings.ToLower(parts[index])
			}
		}
		return parts
	}
	rootLayers, pathLayers := layers(root), layers(path)
	return len(pathLayers) >= len(rootLayers) && slices.Equal(pathLayers[:len(rootLayers)], rootLayers)
}

// readableProjects are the enabled projects whose folder exists, with their normalized folders.
func (brain *Brain) readableProjects(ctx context.Context) []inbox.ReadableProject {
	if brain.options.ProjectLister == nil {
		return nil
	}
	listed, err := brain.options.ProjectLister.Handle(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not list the projects of an advice discussion", "error", err)
		return nil
	}
	var projects []inbox.ReadableProject
	for _, candidate := range listed {
		if !candidate.Enabled {
			continue
		}
		real, err := filepath.EvalSymlinks(candidate.Path)
		if err != nil {
			continue
		}
		if root, ok := resolvePath(real); ok {
			projects = append(projects, inbox.ReadableProject{Name: candidate.Name, Root: root})
		}
	}
	slices.SortFunc(projects, func(left, right inbox.ReadableProject) int { return strings.Compare(left.Name, right.Name) })
	return projects
}

func (brain *Brain) adviceTurnOf(key slotKey) (adviceTurn, bool) {
	brain.turnsMutex.Lock()
	defer brain.turnsMutex.Unlock()
	turn, active := brain.turns[key]
	return turn, active
}

// beginAdviceTurn registers the turn for the permission gate of the session; the returned function ends it.
func (brain *Brain) beginAdviceTurn(chatID string, threadID *string, turn adviceTurn) (end func()) {
	key := newSlotKey(chatID, threadID)
	brain.turnsMutex.Lock()
	brain.turns[key] = turn
	brain.turnsMutex.Unlock()
	return func() {
		brain.turnsMutex.Lock()
		delete(brain.turns, key)
		brain.turnsMutex.Unlock()
	}
}

// adviceTurnFor makes the turn that answers a message replying to an advice, or nil when it replies to none. The
// session must honor the permission gate, because the prompt carries what other people wrote.
func (brain *Brain) adviceTurnFor(ctx context.Context, active *slot, message chat.IncomingMessage) (*adviceTurn, string, error) {
	if brain.options.Advice == nil || message.ReplyToMessageID == nil {
		return nil, "", nil
	}
	advice, found := brain.options.Advice.Resolve(ctx, message)
	if !found {
		return nil, "", nil
	}
	if !active.gated {
		return nil, "", fmt.Errorf("討論建議 #%d 需要尊重權限閘門的 agent：%w", advice.ID, domain.ErrUngatedAgent)
	}
	turn := &adviceTurn{adviceID: advice.ID, replyTo: message.MessageID}
	bound := active.record.ProjectID != nil
	var projects []inbox.ReadableProject
	if !bound {
		projects = brain.readableProjects(ctx)
		turn.roots = make([]string, 0, len(projects))
		for _, project := range projects {
			turn.roots = append(turn.roots, project.Root)
		}
	}
	return turn, inbox.DiscussionNote(advice) + inbox.AdviceReadNote(projects, bound), nil
}

// Busy reports whether the session of the conversation is answering a message now.
func (brain *Brain) Busy(chatID string, threadID *string) bool {
	active := brain.getSlot(chatID, threadID)
	if active == nil || !active.turn.TryLock() {
		return active != nil
	}
	active.turn.Unlock()
	return false
}
