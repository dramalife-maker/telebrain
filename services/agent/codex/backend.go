// Package codex runs the codex CLI as an agent through its non-interactive exec mode: one process per turn.
package codex

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/proc"
)

const (
	stopEndTurn          = "end_turn"
	stopCancelled        = "cancelled"
	defaultPromptTimeout = 600 * time.Second
	missingCompletion    = "codex stream ended without turn.completed"
	maxJSONLLineBytes    = 16 * 1024 * 1024
	initialLineCapacity  = 64 * 1024
	// promptFromStdin is the prompt argument that makes codex read the prompt from standard input.
	promptFromStdin = "-"
)

// isolationArgs are the exec flags of an isolated analysis turn (values unquoted, as in mcpOverrides): a read-only sandbox, no approval requests, no web
// search, neither the user's config.toml nor its rule files, and no session file that could be resumed.
var isolationArgs = []string{
	"--sandbox", "read-only", "-c", "approval_policy=never", "-c", "web_search=disabled",
	"--ignore-user-config", "--ignore-rules", "--ephemeral",
}

// isolationDisabled are the codex features an isolated analysis turn switches off. The flags leave codex some tools: its
// models can still probe which files exist and what a line of them says (openspec codex-untrusted-sandbox).
var isolationDisabled = []string{"shell_tool", "unified_exec", "multi_agent", "apps", "plugins", "hooks", "goals", "image_generation", "view_image"}

// Option customizes a Backend.
type Option func(*Backend)

// WithPromptTimeout sets how long a turn may stay silent before its process tree is ended.
func WithPromptTimeout(timeout time.Duration) Option {
	return func(backend *Backend) { backend.promptTimeout = timeout }
}

// WithEnv adds "name=value" entries to the environment of the codex process; an entry replaces the inherited
// variable of the same name.
func WithEnv(env []string) Option {
	return func(backend *Backend) { backend.env = env }
}

// Backend runs one codex exec process per prompt.
type Backend struct {
	command       string
	args          []string
	env           []string
	promptTimeout time.Duration
}

var _ domain.Backend = (*Backend)(nil)

// NewBackend creates a backend that runs command with the base arguments args before the exec subcommand.
func NewBackend(command string, args []string, options ...Option) *Backend {
	backend := &Backend{command: command, args: args, promptTimeout: defaultPromptTimeout}
	for _, option := range options {
		option(backend)
	}
	return backend
}

// EnforcesPermissionGate implements domain.GateAware: codex sends no permission request, so the permission gate never
// sees a tool.
func (backend *Backend) EnforcesPermissionGate() bool { return false }

// RunsIsolatedAnalysis implements domain.IsolatedAnalyzer: such a turn runs without shell or write access.
func (backend *Backend) RunsIsolatedAnalysis() bool { return true }

// CommandLine is the command followed by the base arguments, as configured.
func (backend *Backend) CommandLine() []string {
	return append([]string{backend.command}, backend.args...)
}

// Open implements domain.Backend; the session has no id until its first turn reports a thread, and the session of an
// isolated analysis turn never has one.
func (backend *Backend) Open(_ context.Context, options domain.OpenOptions) (domain.Session, error) {
	if err := admit(options); err != nil {
		return nil, err
	}
	return &session{backend: backend, options: options}, nil
}

// Resume implements domain.Backend; an empty id has nothing to continue and opens a new session. An isolated analysis
// turn is never resumed.
func (backend *Backend) Resume(ctx context.Context, id string, options domain.OpenOptions) (domain.Session, error) {
	if id == "" {
		return backend.Open(ctx, options)
	}
	if options.IsolatedAnalysis {
		return nil, fmt.Errorf("codex does not resume an isolated analysis turn: %w", domain.ErrUngatedAgent)
	}
	if err := admit(options); err != nil {
		return nil, err
	}
	return &session{backend: backend, options: options, threadID: id}, nil
}

// admit refuses a session that has to ask before every tool unless it is an isolated analysis turn.
func admit(options domain.OpenOptions) error {
	if options.AskBeforeEveryTool && !options.IsolatedAnalysis {
		return fmt.Errorf("codex cannot ask before every tool: %w", domain.ErrUngatedAgent)
	}
	return nil
}

// session is one codex thread; every prompt is its own process.
type session struct {
	backend *Backend
	options domain.OpenOptions

	turnMutex sync.Mutex
	idMutex   sync.Mutex
	threadID  string

	stateMutex sync.Mutex
	running    *exec.Cmd
	cancelled  bool
}

var _ domain.ImageSession = (*session)(nil)

// ID implements domain.Session; it is empty until the first turn has reported its thread id.
func (active *session) ID() string {
	active.idMutex.Lock()
	defer active.idMutex.Unlock()
	return active.threadID
}

func (active *session) setThreadID(id string) {
	active.idMutex.Lock()
	defer active.idMutex.Unlock()
	active.threadID = id
}

// Cancel implements domain.Session: it ends the process tree of the running turn, which then finishes as cancelled.
func (active *session) Cancel(context.Context) error {
	active.stateMutex.Lock()
	defer active.stateMutex.Unlock()
	if active.running != nil {
		active.cancelled = true
		proc.TerminateTree(active.running)
	}
	return nil
}

// startTurn records the process that is running and clears the cancel flag of the previous turn.
func (active *session) startTurn(command *exec.Cmd) {
	active.stateMutex.Lock()
	defer active.stateMutex.Unlock()
	active.running, active.cancelled = command, false
}

// endTurn forgets the running process and says whether Cancel ended it.
func (active *session) endTurn() bool {
	active.stateMutex.Lock()
	defer active.stateMutex.Unlock()
	active.running = nil
	return active.cancelled
}

// Close implements domain.Session; there is no process between turns.
func (active *session) Close(context.Context) error { return nil }

// commandArgs is the argument list of one turn: a continued session resumes by thread id. The working directory is that
// of the process, never an argument: a project path may hold characters cmd.exe reads as commands. The prompt must not
// be an argument either: codex installed as codex.cmd runs through cmd.exe, which executes what an argument
// says after a quote or an ampersand and ends the command at a line break. Every --image must be followed by another
// flag: codex exec takes several values after it and would read the prompt argument as an image.
func (active *session) commandArgs(images []string) []string {
	if active.options.IsolatedAnalysis {
		return active.isolatedCommandArgs(images)
	}
	args := append([]string(nil), active.backend.args...)
	threadID := active.ID()
	if threadID == "" {
		args = append(args, "exec")
	} else {
		args = append(args, "exec", "resume", threadID)
	}
	args = append(args, imageArgs(images)...)
	args = append(args, "--json", "--skip-git-repo-check", "--dangerously-bypass-approvals-and-sandbox")

	args = append(args, active.modelArgs()...)
	args = append(args, mcpOverrides(active.options.MCPServers)...)
	return append(args, promptFromStdin)
}

// isolatedCommandArgs is the argument list of an isolated analysis turn. The configured base arguments must not be part
// of it, because they could undo the isolation; it names no MCP server.
func (active *session) isolatedCommandArgs(images []string) []string {
	args := append([]string{"exec"}, imageArgs(images)...)
	args = append(args, "--json", "--skip-git-repo-check")
	args = append(args, isolationArgs...)
	for _, feature := range isolationDisabled {
		args = append(args, "--disable", feature)
	}

	args = append(args, active.modelArgs()...)
	return append(args, promptFromStdin)
}

// imageArgs attaches each image to the turn.
func imageArgs(images []string) []string {
	var args []string
	for _, image := range images {
		args = append(args, "--image", image)
	}
	return args
}

func (active *session) modelArgs() []string {
	var args []string
	if active.options.Model != nil {
		args = append(args, "-m", *active.options.Model)
	}
	if active.options.Effort != nil {
		args = append(args, "-c", "model_reasoning_effort="+*active.options.Effort)
	}
	return args
}

// environment is the current environment without TERM, plus added, plus the tokens of the MCP servers. Of two entries
// with one name the later one counts.
func environment(added []string, servers []domain.MCPServer) []string {
	var kept []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "TERM=") {
			kept = append(kept, entry)
		}
	}
	return append(append(kept, added...), mcpEnvironment(servers)...)
}

// launch builds the process of one turn. A launcher that runs through cmd.exe refuses an image path with a character
// such as a space; the images are then named relative to the working directory.
func (active *session) launch(images []string) (*exec.Cmd, error) {
	build := func(paths []string) (*exec.Cmd, error) {
		return proc.Command(active.options.Cwd, active.backend.command, active.commandArgs(paths)...)
	}
	command, err := build(images)
	if len(images) > 0 && errors.Is(err, proc.ErrUnsafeBatchLaunch) {
		return build(relativePaths(active.options.Cwd, images))
	}
	return command, err
}

// relativePaths names each path relative to directory; a path that cannot be named so stays as it is.
func relativePaths(directory string, paths []string) []string {
	named := append([]string(nil), paths...)
	root, err := filepath.Abs(directory)
	if err != nil {
		return named
	}
	for index, path := range named {
		if relative, err := filepath.Rel(root, path); err == nil {
			named[index] = relative
		}
	}
	return named
}

// Prompt implements domain.Session: it runs one codex process and reads its JSONL output until it ends.
func (active *session) Prompt(ctx context.Context, text string) (domain.Finished, error) {
	return active.PromptWithImages(ctx, text, nil)
}

// PromptWithImages implements domain.ImageSession.
func (active *session) PromptWithImages(ctx context.Context, text string, images []string) (domain.Finished, error) {
	active.turnMutex.Lock()
	defer active.turnMutex.Unlock()

	servers, keepThread := active.options.MCPServers, active.setThreadID
	if active.options.IsolatedAnalysis {
		servers, keepThread = nil, func(string) {}
	}
	command, err := active.launch(images)
	if err != nil {
		return domain.Finished{}, fmt.Errorf("start codex %q: %w", active.backend.command, err)
	}
	command.Env = environment(active.backend.env, servers)
	proc.Configure(command)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	command.Stdin = strings.NewReader(text)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return domain.Finished{}, fmt.Errorf("codex stdout: %w", err)
	}
	if err := command.Start(); err != nil {
		return domain.Finished{}, fmt.Errorf("start codex %q: %w", active.backend.command, err)
	}
	proc.Started(command)

	active.startTurn(command)
	var timedOut atomic.Bool
	silence := time.AfterFunc(active.backend.promptTimeout, func() {
		timedOut.Store(true)
		proc.TerminateTree(command)
	})
	stopContext := context.AfterFunc(ctx, func() { proc.TerminateTree(command) })

	current := newTurn(active.options.OnEvent, keepThread)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, initialLineCapacity), maxJSONLLineBytes)
	for scanner.Scan() {
		silence.Reset(active.backend.promptTimeout)
		current.handle(scanner.Bytes())
	}
	_ = command.Wait()
	proc.TerminateTree(command)
	silence.Stop()
	stopContext()
	wasCancelled := active.endTurn()

	switch {
	case current.completed:
		return domain.Finished{StopReason: stopEndTurn, Usage: current.usage}, nil
	case wasCancelled:
		return domain.Finished{StopReason: stopCancelled}, nil
	case ctx.Err() != nil:
		return domain.Finished{}, ctx.Err()
	case timedOut.Load():
		return domain.Finished{}, &domain.TimeoutError{Phase: domain.PhasePrompt, Seconds: max(1, int(active.backend.promptTimeout.Seconds()))}
	}
	return domain.Finished{}, errors.New(current.errorText(stderr.String()))
}
