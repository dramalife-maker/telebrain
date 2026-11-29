package settings

import "context"

// LoadState tells whether stored settings exist and are usable.
type LoadState int

// Load states.
const (
	// LoadStateEmpty means no settings row exists yet.
	LoadStateEmpty LoadState = iota
	// LoadStateLoaded means the settings are complete.
	LoadStateLoaded
	// LoadStateInvalid means settings exist but cannot start the runtime.
	LoadStateInvalid
)

// LoadResult is the outcome of Repository.Load.
type LoadResult struct {
	State LoadState
	// Config is set when State is LoadStateLoaded.
	Config Config
	// Reason explains LoadStateInvalid.
	Reason string
}

// Repository stores the settings in the database shared with the Rust implementation.
type Repository interface {
	// Load assembles the stored settings.
	Load(ctx context.Context) (LoadResult, error)
	// Save overwrites the stored settings; callers validate first.
	Save(ctx context.Context, config Config) error
}

// ProviderSource reads the stored AI Providers, also while no complete settings are stored.
type ProviderSource interface {
	Providers(ctx context.Context) ([]ProviderConfig, error)
}

// ProfileDefaults returns the command and arguments an agent of the profile runs when none are configured.
func ProfileDefaults(profile ProfileName) (string, []string) {
	switch profile {
	case ProfileCursor:
		return "agent", []string{"acp"}
	case ProfileKiro:
		return "kiro-cli", []string{"acp"}
	case ProfileCodex:
		return "codex", []string{}
	case ProfileAgy:
		return "agy", []string{"acp"}
	default:
		return "claude-agent-acp", []string{"--allowedTools", "mcp__*"}
	}
}
