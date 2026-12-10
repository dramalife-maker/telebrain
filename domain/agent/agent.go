// Package agent defines the port between the brain and an agent CLI that speaks ACP.
package agent

import (
	"context"
	"fmt"
	"strings"
)

// Mode is how freely the agent may act without asking.
type Mode int

// Session modes; the profile maps them to the agent's own mode ids.
const (
	ModeAuto Mode = iota
	ModeBypass
)

// EventKind says what a streamed agent update is.
type EventKind int

// Streamed update kinds.
const (
	// EventText is a chunk of the visible reply.
	EventText EventKind = iota
	// EventThought is a chunk of reasoning; its content is not kept.
	EventThought
	// EventTool is the start of a tool call.
	EventTool
)

// Event is one streamed update of a prompt turn.
type Event struct {
	Kind EventKind
	// Text is the chunk of an EventText.
	Text string
	// ToolKind and ToolTitle describe an EventTool.
	ToolKind  string
	ToolTitle string
}

// EventSink receives the updates of a session.
type EventSink func(Event)

// PermissionAsk is the agent asking to run a tool; Kind is lower case and "other" for MCP tools.
type PermissionAsk struct {
	Kind  string
	Title string
	// Paths are the files the tool names, without repeats; PathsUnsafe is true when a path field was malformed or a
	// glob or file name pattern can leave its path. Command is the command a tool runs.
	Paths       []string
	PathsUnsafe bool
	// TargetsMalformed is true when a field that names a file the tool works on could not be read.
	TargetsMalformed bool
	// AsksUser is true for a request that carries questions for the user, as AskUserQuestion does.
	AsksUser bool
	// MCPServer is the MCP server of the tool as the agent names it; blank when it names none, as for a tool that is not
	// an MCP tool and for agents that do not report it.
	MCPServer string
	Command   string
	// Glob is the file name filter of a search; blank when the request names none.
	Glob string
}

// PermissionGate decides whether the agent may run the tool of an ask.
type PermissionGate interface {
	Allow(ctx context.Context, ask PermissionAsk) bool
}

// MCPServer is an HTTP MCP server a session may call, with its bearer token.
type MCPServer struct {
	Name  string
	URL   string
	Token string
}

// OpenOptions configure a session.
type OpenOptions struct {
	Cwd        string
	Mode       Mode
	OnEvent    EventSink
	Gate       PermissionGate
	Model      *string
	Effort     *string
	MCPServers []MCPServer
	// AskBeforeEveryTool makes the agent ask Gate before every tool call, whatever its own settings allow. A session
	// whose prompts carry untrusted content needs it. A backend that cannot make its agent do so refuses with
	// ErrUngatedAgent before it starts a process, except an IsolatedAnalyzer for a turn with IsolatedAnalysis;
	// EveryToolAsker tells beforehand.
	AskBeforeEveryTool bool
	// IsolatedAnalysis marks a turn that only analyses untrusted content and needs no tool: it is a new session that is
	// never resumed and has no MCP server. An IsolatedAnalyzer keeps such a turn away from the shell and from writing;
	// other backends ignore the field.
	IsolatedAnalysis bool
	// ReadsImages says that an IsolatedAnalysis turn names image files its agent has to read; without it such a turn
	// needs no tool at all.
	ReadsImages bool
	// MCPToolsOnly marks a session other people talk to: it loads no settings file, memory, connector or MCP server of
	// the user, has no built-in tool, only the tools of MCPServers, and asks Gate before each of them. A backend that
	// cannot make its agent ask refuses with ErrUngatedAgent.
	MCPToolsOnly bool
	// SystemPrompt, when set, replaces the system prompt of the agent; only a profile that can honour MCPToolsOnly
	// applies it.
	SystemPrompt string
}

// Finished is how a prompt turn ended; StopReason is the ACP stop reason such as "end_turn".
type Finished struct {
	StopReason string
	// Usage is the token counts of the turn, nil when the backend reports none.
	Usage *Usage
}

// Session is one live agent conversation.
type Session interface {
	// ID is the ACP session id.
	ID() string
	// Prompt sends text and returns when the turn ends; it fails with *TimeoutError after a long silence.
	Prompt(ctx context.Context, text string) (Finished, error)
	// Cancel asks the agent to stop the running turn.
	Cancel(ctx context.Context) error
	// Close ends the session and its agent process.
	Close(ctx context.Context) error
}

// ImageSession is a Session that can attach image files to a turn beside its text. A Session that is not one reads the
// images only from the paths the text names.
type ImageSession interface {
	Session
	// PromptWithImages is Prompt with the images at the absolute paths attached.
	PromptWithImages(ctx context.Context, text string, images []string) (Finished, error)
}

// Backend opens sessions of one configured agent.
type Backend interface {
	// Open starts a new session.
	Open(ctx context.Context, options OpenOptions) (Session, error)
	// Resume continues the session with id.
	Resume(ctx context.Context, id string, options OpenOptions) (Session, error)
}

// Resolved is the backend of a configured agent with its model and effort.
type Resolved struct {
	Backend Backend
	// Provider is the name of the AI Provider the agent runs on.
	Provider string
	Model    *string
	Effort   *string
}

// Resolver finds an enabled agent by name.
type Resolver interface {
	Resolve(ctx context.Context, name string) (Resolved, error)
}

// Phase is the stage of a session a timeout happened in.
type Phase string

// Timeout phases.
const (
	PhaseInitialization Phase = "初始化握手"
	PhasePrompt         Phase = "prompt 執行"
)

// TimeoutError reports an agent that stayed silent for Seconds.
type TimeoutError struct {
	Phase   Phase
	Seconds int
}

// Error implements error.
func (err *TimeoutError) Error() string {
	return fmt.Sprintf("執行逾時（%s，超過 %d 秒無活動）", err.Phase, err.Seconds)
}

// LoginHint returns a hint line when an agent error looks like an expired CLI login, else "".
func LoginHint(errorText string) string {
	if strings.Contains(strings.ToLower(errorText), "dispatch failure") {
		return "⚠️ 可能是 agent CLI 登入過期，請重新登入後再試。"
	}
	return ""
}
