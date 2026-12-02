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

// UserClientStore writes what the login of the Telegram user account changes, apart from the settings page: a settings
// save never writes the configured flag.
type UserClientStore interface {
	// SaveUserClientLogin stores the credentials of an authorized login and sets the configured flag.
	SaveUserClientLogin(ctx context.Context, apiID int32, apiHash string) error
	// DisableUserClient clears the configured flag and keeps the credentials.
	DisableUserClient(ctx context.Context) error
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
	case ProfileCodex:
		return "codex", []string{}
	case ProfileAgy:
		return "agy", []string{"acp"}
	default:
		return "claude-agent-acp", []string{"--allowedTools", "mcp__*"}
	}
}
