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
var KnownProfiles = []string{ProfileClaudeCode, "cursor", "codex", "agy"}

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

// CLIModel is a model the CLI of a profile reports.
type CLIModel struct {
	ID    string
	Label string
}

// Repository stores the catalog.
type Repository interface {
	// List returns the models of a profile in the order they were added.
	List(ctx context.Context, profile string) ([]Model, error)
	// SetEnabled switches a model on or off and reports whether the model exists.
	SetEnabled(ctx context.Context, profile, modelID string, enabled bool) (bool, error)
	// ReplaceCLIModels makes the source = cli rows of a profile the models: a model that is stored keeps its enabled
	// value, a new model is enabled and a stored model that is not listed is deleted.
	ReplaceCLIModels(ctx context.Context, profile string, models []CLIModel) error
}

// CLIReader reads the models of the CLI of a profile. A read that fails for a reason the operator can act on is a
// *RefreshFailure.
type CLIReader interface {
	ReadModels(ctx context.Context, profile string) ([]CLIModel, error)
}

// RefreshFailure is a CLI read that failed; Reason is plain text without secrets.
type RefreshFailure struct {
	Reason string
}

// Error implements error.
func (failure *RefreshFailure) Error() string { return failure.Reason }

// Rejection is a request the catalog refuses; Status says how: invalid input or a model that is not there.
type Rejection struct {
	Message  string
	NotFound bool
}

// Error implements error.
func (rejection *Rejection) Error() string { return rejection.Message }
