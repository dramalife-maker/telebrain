package agent

import (
	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent/acp"
	"telebrain/services/agent/codex"
)

// backendFactory builds the backend that starts the process launch describes.
type backendFactory func(launch settingsdomain.Launch) domain.Backend

// newRegistry lists every supported profile and how its backend is built. A profile that is not listed is
// not supported; adding an agent is one file for its backend and one entry here.
func newRegistry() map[settingsdomain.ProfileName]backendFactory {
	return map[settingsdomain.ProfileName]backendFactory{
		settingsdomain.ProfileClaudeCode: acpBackend(acp.ClaudeCodeProfile{}),
		settingsdomain.ProfileCursor:     acpBackend(acp.CursorProfile{}),
		settingsdomain.ProfileAgy:        acpBackend(acp.AgyProfile{}),
		settingsdomain.ProfileCodex: func(launch settingsdomain.Launch) domain.Backend {
			return codex.NewBackend(launch.Command, launch.Args, codex.WithEnv(launch.Env))
		},
	}
}

func acpBackend(profile acp.Profile) backendFactory {
	return func(launch settingsdomain.Launch) domain.Backend {
		options := []acp.Option{acp.WithEnv(launch.Env)}
		if launch.ConfigDir != "" {
			options = append(options, acp.WithStartCheck(claudeLoginCheck(launch)))
		}
		return acp.NewBackend(launch.Command, launch.Args, profile, options...)
	}
}
