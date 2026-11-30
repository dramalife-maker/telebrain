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

// ModelSpawner is implemented by a profile whose CLI takes the model and effort as arguments when it starts instead of
// through the session.
type ModelSpawner interface {
	// SpawnModelArgs appends the arguments of the model and effort that are not nil to the arguments of SpawnArgs.
	SpawnModelArgs(args []string, model, effort *string) []string
}

// GateEnforcer is implemented by a profile that declares whether its CLI asks the permission gate before every tool
// call; a profile without it is taken to ask.
type GateEnforcer interface {
	EnforcesPermissionGate() bool
}

// everyToolAsker is implemented by a profile whose CLI can be told, by the request that opens or resumes a session, to
// ask the permission gate before every tool call.
type everyToolAsker interface {
	askEveryToolMeta() map[string]any
}

// ClaudeCodeProfile is the profile of the claude-agent-acp adapter.
type ClaudeCodeProfile struct{}

const (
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

// askEveryToolMeta gives the CLI of claude-agent-acp the rule to ask before every tool, which counts over the allow
// rules of every settings file. Without it the CLI reads files in its working directory, and runs what a settings file
// allows, without asking (.claude/docs/problems/untrusted-turn-gate-gaps.md).
func (ClaudeCodeProfile) askEveryToolMeta() map[string]any {
	permissions := map[string]any{"ask": []string{"*"}}
	return map[string]any{"claudeCode": map[string]any{"options": map[string]any{"settings": map[string]any{"permissions": permissions}}}}
}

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
