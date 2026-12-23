package settings

import "context"

// ClaudeAccountState is what the account folder of a claude-code provider holds.
type ClaudeAccountState string

// The states of a Claude account.
const (
	// ClaudeSignedIn is a login with its email known.
	ClaudeSignedIn ClaudeAccountState = "signed_in"
	// ClaudeSignedInNoEmail is a login whose email could not be read.
	ClaudeSignedInNoEmail ClaudeAccountState = "signed_in_no_email"
	// ClaudeNotSignedIn is a folder that holds no login.
	ClaudeNotSignedIn ClaudeAccountState = "not_signed_in"
	// ClaudeAPIKey is a provider whose environment variables hold ANTHROPIC_API_KEY or ANTHROPIC_AUTH_TOKEN.
	ClaudeAPIKey ClaudeAccountState = "api_key"
)

// ClaudeAccount is the account of a claude-code provider as the settings page shows it. It carries no token: only the
// state, the email and the plan are read from the account folder.
type ClaudeAccount struct {
	ProviderID int64              `json:"provider_id"`
	State      ClaudeAccountState `json:"state"`
	Email      string             `json:"email"`
	Plan       string             `json:"plan"`
}

// ClaudeAccountReader reads the account of every claude-code provider.
type ClaudeAccountReader interface {
	// ClaudeAccounts lists the accounts of the stored claude-code providers, by id; it starts no process.
	ClaudeAccounts(ctx context.Context) ([]ClaudeAccount, error)
}
