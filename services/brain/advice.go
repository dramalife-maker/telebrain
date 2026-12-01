package brain

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/inbox"
	"telebrain/domain/project"
)

// AdviceDiscussion connects the brain to the discussion of inbox advice.
type AdviceDiscussion interface {
	// Resolve finds the advice a message replies to and records the message in its discussion once; found is false when
	// the message replies to no advice, or to one that is resolved.
	Resolve(ctx context.Context, message chat.IncomingMessage) (advice inbox.AdviceBatch, found bool)
	// RecordReply keeps a reply of the brain in the discussion; messageID is nil when the brain knows no Telegram message
	// of the reply.
	RecordReply(ctx context.Context, adviceID int64, text, chatID string, threadID *string, messageID *int64)
}

// adviceTurn is a turn that discusses an advice: the placeholder replies to the message that started it, the session may
// only read the project folders in roots, and the reply is recorded in the discussion.
type adviceTurn struct {
	adviceID int64
	replyTo  string
	// roots are the normalized folders of the enabled projects.
	roots []string
}

// adviceReadGate decides the requests of a session that can discuss an advice. Outside an advice discussion turn it is
// the base gate. During one, in a session bound to a project or not, only these are allowed: a read or a search whose
// paths all lie in the project folders of the turn and reach no secret file, and a tool of the brain that the base gate
// lists. Everything else is refused with a line in the audit log.
type adviceReadGate struct {
	base  domain.PermissionGate
	brain *Brain
	key   slotKey
	// projectDir is the folder of the project the session is bound to; blank for a session without one.
	projectDir string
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

func (gate *ProjectGate) allowsTitle(title string) bool {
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
	if ask.Kind == "read" || ask.Kind == "search" {
		// a search that names no path searches the working directory, which is a project folder in a bound session
		if ask.Kind == "search" && len(ask.Paths) == 0 && gate.projectDir != "" {
			ask.Paths = []string{gate.projectDir}
		}
		if pathsInsideRoots(ask, turn.roots) && !reachesSecret(ask) {
			slog.InfoContext(ctx, "advice discussion allowed a read", "advice", turn.adviceID, "kind", ask.Kind, "paths", ask.Paths)
			return true
		}
	}
	return gate.refuse(ctx, turn, ask)
}

// refuse logs the refusal of an ask of the discussion turn, writes it in the audit log and returns false.
func (gate *adviceReadGate) refuse(ctx context.Context, turn adviceTurn, ask domain.PermissionAsk) bool {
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
		resolved, ok := project.RealPath(path)
		if !ok || !slices.ContainsFunc(roots, func(root string) bool { return pathWithin(root, resolved) }) {
			return false
		}
	}
	return true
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
		root, ok := project.RealPath(candidate.Path)
		if !ok {
			continue
		}
		if _, err := os.Stat(root); err == nil {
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

// refuseDiscussion keeps the refusal of an advice discussion in that discussion, where the console shows it, and
// returns the error whose notice the chat is told.
func (brain *Brain) refuseDiscussion(ctx context.Context, adviceID int64, provider, chatID string, threadID *string) error {
	refused := &domain.DiscussionRefusedError{AdviceID: adviceID, Provider: provider}
	brain.options.Advice.RecordReply(ctx, adviceID, refused.OperatorNotice(), chatID, threadID, nil)
	return refused
}

// adviceTurnFor makes the turn that answers a message replying to an advice, or nil when it replies to none. The
// session must pass domain.RequireGated, because the prompt carries what other people wrote.
func (brain *Brain) adviceTurnFor(ctx context.Context, active *slot, message chat.IncomingMessage) (*adviceTurn, string, error) {
	if brain.options.Advice == nil || message.ReplyToMessageID == nil {
		return nil, "", nil
	}
	advice, found := brain.options.Advice.Resolve(ctx, message)
	if !found {
		return nil, "", nil
	}
	if !active.gated {
		return nil, "", brain.refuseDiscussion(ctx, advice.ID, active.provider, message.ConversationID, message.ThreadID)
	}
	turn := &adviceTurn{adviceID: advice.ID, replyTo: message.MessageID}
	projects := brain.readableProjects(ctx)
	for _, readable := range projects {
		turn.roots = append(turn.roots, readable.Root)
	}
	return turn, inbox.DiscussionNote(advice) + inbox.AdviceReadNote(projects), nil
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
