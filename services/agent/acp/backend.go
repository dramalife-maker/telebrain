// Package agent runs agent CLIs that speak the Agent Client Protocol over stdio.
package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/proc"
)

const (
	defaultInitTimeout   = 60 * time.Second
	defaultPromptTimeout = 600 * time.Second
	defaultCloseGrace    = 5 * time.Second
	protocolVersion      = 1

	methodInitialize       = "initialize"
	methodNewSession       = "session/new"
	methodSetMode          = "session/set_mode"
	methodSetConfigOption  = "session/set_config_option"
	methodPrompt           = "session/prompt"
	methodCancel           = "session/cancel"
	methodUpdate           = "session/update"
	methodRequestPermision = "session/request_permission"
)

// Option customizes a Backend.
type Option func(*Backend)

// WithTimeouts sets how long the handshake may take and how long a turn may stay silent.
func WithTimeouts(initialization, prompt time.Duration) Option {
	return func(backend *Backend) {
		backend.initTimeout, backend.promptTimeout = initialization, prompt
	}
}

// WithCloseGrace sets how long Close waits for the agent to leave after its input closes before it ends the process tree.
func WithCloseGrace(grace time.Duration) Option {
	return func(backend *Backend) { backend.closeGrace = grace }
}

// WithEnv adds "name=value" entries to the environment of the agent process; an entry replaces the inherited
// variable of the same name.
func WithEnv(env []string) Option {
	return func(backend *Backend) { backend.env = env }
}

// WithStartCheck sets a check made before every session starts a process; an error ends the start with it.
func WithStartCheck(check func() error) Option {
	return func(backend *Backend) { backend.startCheck = check }
}

// Backend starts one agent process per session.
type Backend struct {
	command       string
	args          []string
	env           []string
	startCheck    func() error
	profile       Profile
	initTimeout   time.Duration
	promptTimeout time.Duration
	closeGrace    time.Duration
}

var _ domain.Backend = (*Backend)(nil)

// EnforcesPermissionGate implements domain.GateAware: an ACP session asks the permission gate before it runs a tool.
func (backend *Backend) EnforcesPermissionGate() bool { return true }

// AsksBeforeEveryTool implements domain.EveryToolAsker: only a profile with a request setting for it can be told to ask
// before every tool call.
func (backend *Backend) AsksBeforeEveryTool() bool {
	_, canAsk := backend.profile.(everyToolAsker)
	return canAsk
}

// NewBackend creates a backend that runs command with the base arguments args.
func NewBackend(command string, args []string, profile Profile, options ...Option) *Backend {
	backend := &Backend{
		command: command, args: args, profile: profile,
		initTimeout: defaultInitTimeout, promptTimeout: defaultPromptTimeout, closeGrace: defaultCloseGrace,
	}
	for _, option := range options {
		option(backend)
	}
	return backend
}

// CommandLine is the command followed by the base arguments, as configured.
func (backend *Backend) CommandLine() []string {
	return append([]string{backend.command}, backend.args...)
}

// Open implements domain.Backend.
func (backend *Backend) Open(ctx context.Context, options domain.OpenOptions) (domain.Session, error) {
	return backend.start(ctx, "", options)
}

// Resume implements domain.Backend.
func (backend *Backend) Resume(ctx context.Context, id string, options domain.OpenOptions) (domain.Session, error) {
	return backend.start(ctx, id, options)
}

func (backend *Backend) start(ctx context.Context, resumeID string, options domain.OpenOptions) (domain.Session, error) {
	// 1. 要求每個工具都徵詢而做不到時，不啟動行程
	if (options.AskBeforeEveryTool || options.MCPToolsOnly) && !backend.AsksBeforeEveryTool() {
		return nil, fmt.Errorf("this agent cannot be told to ask before every tool: %w", domain.ErrUngatedAgent)
	}

	if backend.startCheck != nil {
		if err := backend.startCheck(); err != nil {
			return nil, err
		}
	}

	// 2. 啟動 agent 行程
	command, err := proc.Command("", backend.command, backend.profile.SpawnArgs(backend.args, options.Mode)...)
	if err != nil {
		return nil, fmt.Errorf("start agent %q: %w", backend.command, err)
	}
	command.Env = backend.environment()
	proc.Configure(command)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("agent stdin: %w", err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("agent stdout: %w", err)
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("agent stderr: %w", err)
	}
	slog.InfoContext(ctx, "spawning ACP agent", "command", backend.command, "profile", backend.profile.Name())
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start agent %q: %w", backend.command, err)
	}
	proc.Started(command)
	go logLines(stderr)

	// 3. 建立連線並完成握手
	active := &session{backend: backend, command: command, stdin: stdin, options: options}
	active.conn = newConnection(stdout, stdin, active.handleRequest, active.handleNotification)
	initCtx, cancel := context.WithTimeout(ctx, backend.initTimeout)
	defer cancel()
	id, err := active.handshake(initCtx, resumeID)
	if err != nil {
		active.kill()
		if errors.Is(initCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, &domain.TimeoutError{Phase: domain.PhaseInitialization, Seconds: max(1, int(backend.initTimeout.Seconds()))}
		}
		return nil, err
	}
	active.id = id
	return active, nil
}

// environment is the environment of the agent process; nil inherits the environment of this process.
func (backend *Backend) environment() []string {
	if len(backend.env) == 0 {
		return nil
	}
	return append(os.Environ(), backend.env...)
}

func logLines(reader io.Reader) {
	buffer := make([]byte, 4096)
	for {
		count, err := reader.Read(buffer)
		if count > 0 {
			slog.Debug("agent stderr", "text", strings.TrimSpace(string(buffer[:count])))
		}
		if err != nil {
			return
		}
	}
}

// session is one agent process with one ACP session.
type session struct {
	backend *Backend
	command *exec.Cmd
	stdin   io.Closer
	conn    *connection
	options domain.OpenOptions
	id      string

	closeOnce sync.Once
}

var _ domain.Session = (*session)(nil)

type mcpHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type mcpServerParam struct {
	Type    string      `json:"type"`
	Name    string      `json:"name"`
	URL     string      `json:"url"`
	Headers []mcpHeader `json:"headers"`
}

type fileCapabilities struct {
	ReadTextFile  bool `json:"readTextFile"`
	WriteTextFile bool `json:"writeTextFile"`
}

type clientCapabilities struct {
	FS       fileCapabilities `json:"fs"`
	Terminal bool             `json:"terminal"`
}

type initializeParams struct {
	ProtocolVersion    int                `json:"protocolVersion"`
	ClientCapabilities clientCapabilities `json:"clientCapabilities"`
}

type sessionIDResult struct {
	SessionID string `json:"sessionId"`
}

type setModeParams struct {
	SessionID string `json:"sessionId"`
	ModeID    string `json:"modeId"`
}

type configOptionParams struct {
	SessionID string `json:"sessionId"`
	ConfigID  string `json:"configId"`
	Value     string `json:"value"`
}

// handshake initializes the connection, authenticates, opens or resumes the session and applies mode, model and effort;
// every agent specific step belongs to the profile.
func (active *session) handshake(ctx context.Context, resumeID string) (string, error) {
	profile := active.backend.profile
	if err := active.conn.call(ctx, methodInitialize, initializeParams{ProtocolVersion: protocolVersion}, nil); err != nil {
		return "", fmt.Errorf("initialize agent: %w", err)
	}
	if err := profile.Authenticate(ctx, active.conn); err != nil {
		return "", fmt.Errorf("authenticate agent: %w", err)
	}
	params := SessionParams{Cwd: active.options.Cwd, MCPServers: mcpPayload(active.options.MCPServers)}
	asker, canAsk := profile.(everyToolAsker)
	if canAsk {
		params.Meta = asker.sessionMeta(active.options)
	}
	id := resumeID
	if resumeID == "" {
		var result sessionIDResult
		if err := active.conn.call(ctx, methodNewSession, params, &result); err != nil {
			return "", fmt.Errorf("open agent session: %w", err)
		}
		id = result.SessionID
	} else if err := profile.Resume(ctx, active.conn, resumeID, params); err != nil {
		return "", err
	}
	if canAsk && (active.options.IsolatedAnalysis || active.options.MCPToolsOnly) {
		if err := setSessionMode(ctx, active.conn, id, asker.analysisModeID()); err != nil {
			return "", err
		}
	} else if err := profile.ApplyMode(ctx, active.conn, id, active.options.Mode); err != nil {
		return "", err
	}
	if err := profile.ApplyModelEffort(ctx, active.conn, id, active.options.Model, active.options.Effort); err != nil {
		return "", err
	}
	return id, nil
}

func mcpPayload(servers []domain.MCPServer) []mcpServerParam {
	payload := make([]mcpServerParam, 0, len(servers))
	for _, server := range servers {
		payload = append(payload, mcpServerParam{
			Type: "http", Name: server.Name, URL: server.URL,
			Headers: []mcpHeader{{Name: "Authorization", Value: "Bearer " + server.Token}},
		})
	}
	return payload
}

// ID implements domain.Session.
func (active *session) ID() string { return active.id }

type promptBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type promptParams struct {
	SessionID string        `json:"sessionId"`
	Prompt    []promptBlock `json:"prompt"`
}

type promptResult struct {
	StopReason string `json:"stopReason"`
	// Usage is what an agent that counts the tokens of a turn reports with it, such as claude-agent-acp.
	Usage *struct {
		InputTokens       *int64 `json:"inputTokens"`
		OutputTokens      *int64 `json:"outputTokens"`
		CachedReadTokens  *int64 `json:"cachedReadTokens"`
		CachedWriteTokens *int64 `json:"cachedWriteTokens"`
	} `json:"usage"`
}

// finished is the end of the turn of the result.
func (result promptResult) finished() domain.Finished {
	finished := domain.Finished{StopReason: result.StopReason}
	if usage := result.Usage; usage != nil {
		finished.Usage = &domain.Usage{
			InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
			CacheReadTokens: usage.CachedReadTokens, CacheWriteTokens: usage.CachedWriteTokens,
		}
	}
	return finished
}

type promptOutcome struct {
	result promptResult
	err    error
}

// Prompt implements domain.Session. The turn fails with a *domain.TimeoutError, and the agent process is
// killed, once the agent stays silent for the prompt timeout.
func (active *session) Prompt(ctx context.Context, text string) (domain.Finished, error) {
	active.conn.touch()
	outcome := make(chan promptOutcome, 1)
	go func() {
		var result promptResult
		err := active.conn.call(ctx, methodPrompt, promptParams{SessionID: active.id, Prompt: []promptBlock{{Type: "text", Text: text}}}, &result)
		outcome <- promptOutcome{result: result, err: err}
	}()
	idle := active.backend.promptTimeout
	for {
		remaining := idle - active.conn.idleFor()
		if remaining <= 0 {
			active.kill()
			return domain.Finished{}, &domain.TimeoutError{Phase: domain.PhasePrompt, Seconds: max(1, int(idle.Seconds()))}
		}
		timer := time.NewTimer(remaining)
		select {
		case result := <-outcome:
			timer.Stop()
			if result.err != nil {
				return domain.Finished{}, result.err
			}
			return result.result.finished(), nil
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return domain.Finished{}, ctx.Err()
		}
	}
}

type cancelParams struct {
	SessionID string `json:"sessionId"`
}

// Cancel implements domain.Session.
func (active *session) Cancel(context.Context) error {
	return active.conn.notify(methodCancel, cancelParams{SessionID: active.id})
}

// Close implements domain.Session.
func (active *session) Close(context.Context) error {
	active.closeOnce.Do(func() {
		_ = active.stdin.Close()
		exited := make(chan struct{})
		go func() {
			_ = active.command.Wait()
			close(exited)
		}()
		select {
		case <-exited:
			proc.TerminateTree(active.command)
		case <-time.After(active.backend.closeGrace):
			proc.TerminateTree(active.command)
			<-exited
		}
	})
	return nil
}

// kill ends the agent process tree and then closes its input; the tree must be ended before the input closes.
func (active *session) kill() {
	active.closeOnce.Do(func() {
		proc.TerminateTree(active.command)
		_ = active.stdin.Close()
		_ = active.command.Wait()
	})
}

type updateParams struct {
	Update struct {
		SessionUpdate string `json:"sessionUpdate"`
		Title         string `json:"title"`
		Kind          string `json:"kind"`
		// Content is an object in a message chunk and an array in a tool call.
		Content json.RawMessage `json:"content"`
	} `json:"update"`
}

// textOf is the text of the content of a message chunk; ok is false for any other content.
func textOf(content json.RawMessage) (text string, ok bool) {
	var block struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &block) != nil || block.Type != "text" {
		return "", false
	}
	return block.Text, true
}

func (active *session) handleNotification(method string, params json.RawMessage) {
	if method != methodUpdate || active.options.OnEvent == nil {
		return
	}
	var decoded updateParams
	if err := json.Unmarshal(params, &decoded); err != nil {
		return
	}
	update := decoded.Update
	switch update.SessionUpdate {
	case "agent_message_chunk":
		if text, ok := textOf(update.Content); ok {
			active.options.OnEvent(domain.Event{Kind: domain.EventText, Text: text})
		}
	case "agent_thought_chunk":
		active.options.OnEvent(domain.Event{Kind: domain.EventThought})
	case "tool_call":
		active.options.OnEvent(domain.Event{Kind: domain.EventTool, ToolKind: update.Kind, ToolTitle: update.Title})
	}
}

type permissionOption struct {
	OptionID string `json:"optionId"`
	Kind     string `json:"kind"`
}

type permissionParams struct {
	ToolCall struct {
		ToolCallID string          `json:"toolCallId"`
		Title      string          `json:"title"`
		Kind       string          `json:"kind"`
		Locations  json.RawMessage `json:"locations"`
		RawInput   json.RawMessage `json:"rawInput"`
		Meta       json.RawMessage `json:"_meta"`
	} `json:"toolCall"`
	Options []permissionOption `json:"options"`
}

type permissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

type permissionResult struct {
	Outcome permissionOutcome `json:"outcome"`
}

func (active *session) handleRequest(ctx context.Context, method string, params json.RawMessage) (any, *rpcError) {
	if method != methodRequestPermision {
		return nil, &rpcError{Code: errorCodeMethodNotFound, Message: "method not found: " + method}
	}
	var decoded permissionParams
	if err := json.Unmarshal(params, &decoded); err != nil {
		return nil, &rpcError{Code: -32602, Message: err.Error()}
	}
	title := decoded.ToolCall.Title
	if title == "" {
		title = decoded.ToolCall.ToolCallID
	}
	allowed := false
	if active.options.Gate != nil {
		access := accessOf(decoded.ToolCall.Locations, decoded.ToolCall.RawInput)
		allowed = active.options.Gate.Allow(ctx, domain.PermissionAsk{
			Kind: permissionKind(decoded.ToolCall.Kind), Title: title, Paths: access.paths, PathsUnsafe: access.unsafe, TargetsMalformed: access.malformed,
			Command: access.command, Glob: access.glob, AsksUser: access.asksUser, MCPServer: mcpServerOf(decoded.ToolCall.Meta),
		})
	}
	return permissionResult{Outcome: pickOutcome(decoded.Options, allowed)}, nil
}

// permissionKind is the lower case kind of a tool call without separators; "other" when absent.
func permissionKind(kind string) string {
	if kind == "" {
		return "other"
	}
	return strings.ToLower(strings.ReplaceAll(kind, "_", ""))
}

// pickOutcome selects the once option of the wanted direction, else the always option, else cancels.
func pickOutcome(options []permissionOption, allow bool) permissionOutcome {
	once, always := "reject_once", "reject_always"
	if allow {
		once, always = "allow_once", "allow_always"
	}
	for _, kind := range []string{once, always} {
		for _, option := range options {
			if option.Kind == kind {
				return permissionOutcome{Outcome: "selected", OptionID: option.OptionID}
			}
		}
	}
	return permissionOutcome{Outcome: "cancelled"}
}
