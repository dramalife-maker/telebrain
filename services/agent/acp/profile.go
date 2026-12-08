package acp

import (
	"context"
	"slices"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
)

// Profile holds what differs between ACP agent CLIs: spawn flags and the steps taken after the connection is up.
type Profile interface {
	// Name is the profile name of the settings.
	Name() settingsdomain.ProfileName
	// SpawnArgs returns the command line arguments for the configured base arguments.
	SpawnArgs(base []string, mode domain.Mode) []string
	// Authenticate runs after initialize; a profile without an authenticate step does nothing.
	Authenticate(ctx context.Context, rpc RPC) error
	// ApplyMode switches the session to the agent mode that matches mode.
	ApplyMode(ctx context.Context, rpc RPC, sessionID string, mode domain.Mode) error
	// Resume continues the stored session.
	Resume(ctx context.Context, rpc RPC, sessionID string, params SessionParams) error
	// ApplyModelEffort sets the model and effort that are not nil.
	ApplyModelEffort(ctx context.Context, rpc RPC, sessionID string, model, effort *string) error
}

// everyToolAsker is implemented by a profile whose CLI can be told, by the request that opens or resumes a session, to
// ask the permission gate before every tool call. The same request narrows the tools of an analysis session.
type everyToolAsker interface {
	// sessionMeta is the _meta of that request for a session with options; nil when it needs none.
	sessionMeta(options domain.OpenOptions) map[string]any
	// analysisModeID is the session mode of an analysis session, one that accepts nothing by itself.
	analysisModeID() string
}

// ClaudeCodeProfile is the profile of the claude-agent-acp adapter.
type ClaudeCodeProfile struct{}

const (
	claudeDefault          = "default"
	claudeAcceptEdits      = "acceptEdits"
	claudeBypassPermission = "bypassPermissions"
	allowedToolsFlag       = "--allowedTools"
	permissionModeFlag     = "--permission-mode"
	allowAllMCPTools       = "mcp__*"
)

var _ Profile = ClaudeCodeProfile{}

// Name implements Profile.
func (ClaudeCodeProfile) Name() settingsdomain.ProfileName { return settingsdomain.ProfileClaudeCode }

// SpawnArgs appends --allowedTools mcp__* and --permission-mode unless the base arguments already carry them.
func (profile ClaudeCodeProfile) SpawnArgs(base []string, mode domain.Mode) []string {
	args := slices.Clone(base)
	if !slices.Contains(args, allowedToolsFlag) {
		args = append(args, allowedToolsFlag, allowAllMCPTools)
	}
	if !slices.Contains(args, permissionModeFlag) {
		args = append(args, permissionModeFlag, profile.ModeID(mode))
	}
	return args
}

// deniedBesideRead are the tools an analysis session that reads images is refused by name: those that write, run
// commands, search files, start agents or reach the network, and every MCP tool. "*" cannot be used there, as it takes
// Read away too.
var deniedBesideRead = []string{"Write", "Edit", "NotebookEdit", "Bash", "PowerShell", "Monitor", "Task", "Agent", "Glob", "Grep", "WebFetch", "WebSearch", "mcp__*"}

// builtInTools are the built-in tools of Claude Code, refused by name in an MCPToolsOnly session: "*" or "mcp__*" would
// refuse the tools of its MCP server too.
var builtInTools = []string{
	"Agent", "AskUserQuestion", "Bash", "BashOutput", "CronCreate", "CronDelete", "CronList", "Edit", "EnterPlanMode",
	"EnterWorktree", "ExitPlanMode", "ExitWorktree", "Glob", "Grep", "KillShell", "ListMcpResourcesTool", "LSP", "Monitor",
	"NotebookEdit", "PowerShell", "PushNotification", "Read", "ReadMcpResourceTool", "RemoteTrigger", "SendMessage", "Skill",
	"SlashCommand", "Task", "TaskCreate", "TaskGet", "TaskList", "TaskOutput", "TaskStop", "TaskUpdate", "TodoWrite",
	"ToolSearch", "WebFetch", "WebSearch", "Workflow", "Write",
}

// mcpToolsOnlySettings are the settings of an MCPToolsOnly session beside the rule to ask before every tool.
func mcpToolsOnlySettings() map[string]any {
	return map[string]any{
		"permissions":       map[string]any{"ask": []string{"*"}},
		"autoMemoryEnabled": false, "disableClaudeAiConnectors": true, "disableAllHooks": true, "includeGitInstructions": false,
	}
}

// mcpToolsOnlyEnv is the environment of an MCPToolsOnly session. With tool search off the MCP tools are listed to the
// model without ToolSearch. The session origin keeps the email address of the signed-in account out of the context of
// the model; it must be checked again when the CLI is upgraded (.claude/docs/problems/untrusted-turn-gate-gaps.md).
func mcpToolsOnlyEnv() map[string]string {
	return map[string]string{"ENABLE_TOOL_SEARCH": "false", "CLAUDE_CODE_SESSION_ORIGIN": "claude_ai_chat"}
}

// sessionMeta implements everyToolAsker with _meta.claudeCode.options of claude-agent-acp.
//
// AskBeforeEveryTool sets the rule to ask before every tool, which counts over the allow rules of every settings file;
// without it the CLI reads files in its working directory, and runs what a settings file allows, without asking
// (.claude/docs/problems/untrusted-turn-gate-gaps.md). IsolatedAnalysis loads no settings file, and so none of the MCP
// servers and plugins the user configured, and leaves no built-in tool, or only Read when the turn reads images.
func (ClaudeCodeProfile) sessionMeta(options domain.OpenOptions) map[string]any {
	claude := map[string]any{}
	if options.AskBeforeEveryTool {
		claude["settings"] = map[string]any{"permissions": map[string]any{"ask": []string{"*"}}}
	}
	if options.IsolatedAnalysis {
		claude["settingSources"] = []string{}
		claude["tools"], claude["disallowedTools"] = []string{}, []string{"*"}
		if options.ReadsImages {
			claude["tools"], claude["disallowedTools"] = []string{"Read"}, deniedBesideRead
		}
	}
	if options.MCPToolsOnly {
		claude["settings"] = mcpToolsOnlySettings()
		claude["settingSources"] = []string{}
		claude["tools"], claude["disallowedTools"] = []string{}, builtInTools
		claude["strictMcpConfig"] = true
		claude["env"] = mcpToolsOnlyEnv()
	}
	meta := map[string]any{}
	if len(claude) > 0 {
		meta["claudeCode"] = map[string]any{"options": claude}
	}
	if options.SystemPrompt != "" {
		meta["systemPrompt"] = options.SystemPrompt
	}
	if len(meta) == 0 {
		return nil
	}
	return meta
}

// analysisModeID implements everyToolAsker.
func (ClaudeCodeProfile) analysisModeID() string { return claudeDefault }

// ModeID is the session mode id of mode.
func (ClaudeCodeProfile) ModeID(mode domain.Mode) string {
	if mode == domain.ModeBypass {
		return claudeBypassPermission
	}
	return claudeAcceptEdits
}

// Authenticate implements Profile; claude-agent-acp has no authenticate step.
func (ClaudeCodeProfile) Authenticate(context.Context, RPC) error { return nil }

// ApplyMode implements Profile with session/set_mode.
func (profile ClaudeCodeProfile) ApplyMode(ctx context.Context, rpc RPC, sessionID string, mode domain.Mode) error {
	return setSessionMode(ctx, rpc, sessionID, profile.ModeID(mode))
}

// Resume implements Profile with session/resume.
func (ClaudeCodeProfile) Resume(ctx context.Context, rpc RPC, sessionID string, params SessionParams) error {
	return resumeWith(ctx, rpc, "session/resume", sessionID, params)
}

// ApplyModelEffort implements Profile with config options.
func (ClaudeCodeProfile) ApplyModelEffort(ctx context.Context, rpc RPC, sessionID string, model, effort *string) error {
	return setModelAndEffort(ctx, rpc, sessionID, model, effort)
}
