// Package entity holds value objects and enumerations without framework dependencies.
package entity

// Mode is the runtime mode of the process.
type Mode string

// Runtime modes.
const (
	// ModeSetup serves only the settings API because the settings are missing or unusable.
	ModeSetup Mode = "setup"
	// ModeRunning serves the full runtime.
	ModeRunning Mode = "running"
)
