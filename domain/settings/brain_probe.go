package settings

import (
	"context"
	"errors"
)

// ErrUnknownBrainProfile names a profile that cannot be a brain.
var ErrUnknownBrainProfile = errors.New("unknown brain profile")

// BrainProfile is one brain the first-run setup offers.
type BrainProfile struct {
	Profile ProfileName
	// Command is the command the default provider of the profile runs.
	Command string
	// Installed reports whether Command is found on PATH.
	Installed bool
	// SupportsInbox reports whether the profile may analyse untrusted inbox content (agent.RequireAnalysis passes it).
	SupportsInbox bool
}

// BrainProfiles are the profiles the first-run setup offers, in the order it lists them.
func BrainProfiles() []ProfileName {
	return []ProfileName{ProfileClaudeCode, ProfileCursor, ProfileAgy, ProfileKiro, ProfileCodex}
}

// BrainProbe inspects the agent CLIs of the brain profiles without using a model.
type BrainProbe interface {
	// Detect lists the BrainProfiles; it starts no process. Providers that cannot be read count as the defaults.
	Detect(ctx context.Context) []BrainProfile
	// Handshake starts the default provider of the profile, completes its initialization and ends the process tree.
	// It opens no session and sends no prompt. A failure carries a text the operator can read; a profile that is not
	// one of BrainProfiles is ErrUnknownBrainProfile.
	Handshake(ctx context.Context, profile ProfileName) error
}
