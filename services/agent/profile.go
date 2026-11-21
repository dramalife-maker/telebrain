package agent

import (
	"fmt"
	"slices"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
)

// Profile holds what differs between agent CLIs: spawn flags, mode ids and the resume method.
type Profile interface {
	// Name is the profile name of the settings.
	Name() settingsdomain.ProfileName
	// SpawnArgs returns the command line arguments for the configured base arguments.
	SpawnArgs(base []string, mode domain.Mode) []string
	// ModeID is the ACP session mode id of mode.
	ModeID(mode domain.Mode) string
	// ResumeMethod is the ACP method that continues an existing session.
	ResumeMethod() string
	// DefaultCommand is the executable used when the agent settings name none.
	DefaultCommand() string
	// DefaultArgs are the arguments used when the agent settings give none.
	DefaultArgs() []string
}

// ProfileFor returns the profile of name; a profile that is not ported yet is an error.
func ProfileFor(name settingsdomain.ProfileName) (Profile, error) {
	if name == settingsdomain.ProfileClaudeCode {
		return ClaudeCodeProfile{}, nil
	}
	return nil, fmt.Errorf("agent profile %q 尚未支援", name)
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

// ModeID implements Profile.
func (ClaudeCodeProfile) ModeID(mode domain.Mode) string {
	if mode == domain.ModeBypass {
		return claudeBypassPermission
	}
	return claudeAcceptEdits
}

// ResumeMethod implements Profile.
func (ClaudeCodeProfile) ResumeMethod() string { return "session/resume" }

// DefaultCommand implements Profile.
func (ClaudeCodeProfile) DefaultCommand() string { return "claude-agent-acp" }

// DefaultArgs implements Profile.
func (ClaudeCodeProfile) DefaultArgs() []string { return []string{allowedToolsFlag, allowAllMCPTools} }
