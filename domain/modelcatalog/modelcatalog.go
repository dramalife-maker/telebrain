// Package modelcatalog holds the models each agent profile can be asked to use, and which of them are switched on.
package modelcatalog

import (
	"context"
	"slices"
)

// ProfileClaudeCode is the profile whose models are only the built-in ones; every other profile also reads the models
// its CLI reports.
const ProfileClaudeCode = "claude-code"

// KnownProfiles are the profiles the catalog has models for.
var KnownProfiles = []string{ProfileClaudeCode, "cursor", "kiro", "codex", "agy"}

// IsKnownProfile reports whether name is a profile of the catalog.
func IsKnownProfile(name string) bool { return slices.Contains(KnownProfiles, name) }

// Sources of a model.
const (
	SourceSeed = "seed"
	SourceCLI  = "cli"
)

// Model is one model of a profile.
type Model struct {
	ID      string
	Label   string
	Source  string
	Enabled bool
}

// Repository stores the catalog.
type Repository interface {
	// List returns the models of a profile in the order they were added.
	List(ctx context.Context, profile string) ([]Model, error)
	// SetEnabled switches a model on or off and reports whether the model exists.
	SetEnabled(ctx context.Context, profile, modelID string, enabled bool) (bool, error)
}

// Rejection is a request the catalog refuses; Status says how: invalid input or a model that is not there.
type Rejection struct {
	Message  string
	NotFound bool
}

// Error implements error.
func (rejection *Rejection) Error() string { return rejection.Message }
