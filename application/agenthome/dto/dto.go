// Package dto holds what the agent home queries return.
package dto

import settingsdomain "telebrain/domain/settings"

// Agent is one stored agent with its resolved home.
type Agent struct {
	ID   int64
	Name string
	// HomeDir is the configured home, blank for the default one.
	HomeDir string
	// Home is the folder the home resolves to, DefaultHome the one a blank HomeDir resolves to.
	Home        string
	DefaultHome string
	Projects    []int64
	// GitignoreWarning: the home is a git working tree that does not ignore the memory file.
	GitignoreWarning bool
	// ProviderKind is the kind of the AI Provider the agent runs on.
	ProviderKind settingsdomain.ProfileName
}
