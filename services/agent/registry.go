package agent

import (
	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent/acp"
	"telebrain/services/agent/codex"
)

// backendFactory builds the backend of an agent that runs command with the base arguments args.
type backendFactory func(command string, args []string) domain.Backend

// newRegistry lists every supported profile and how its backend is built. A profile that is not listed is
// not supported; adding an agent is one file for its backend and one entry here.
func newRegistry() map[settingsdomain.ProfileName]backendFactory {
	return map[settingsdomain.ProfileName]backendFactory{
		settingsdomain.ProfileClaudeCode: acpBackend(acp.ClaudeCodeProfile{}),
		settingsdomain.ProfileCursor:     acpBackend(acp.CursorProfile{}),
		settingsdomain.ProfileAgy:        acpBackend(acp.AgyProfile{}),
		settingsdomain.ProfileKiro:       acpBackend(acp.KiroProfile{}),
		settingsdomain.ProfileCodex: func(command string, args []string) domain.Backend {
			return codex.NewBackend(command, args)
		},
	}
}

func acpBackend(profile acp.Profile) backendFactory {
	return func(command string, args []string) domain.Backend {
		return acp.NewBackend(command, args, profile)
	}
}
