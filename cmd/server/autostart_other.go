//go:build !windows

package servercmd

import onboardingdomain "telebrain/domain/onboarding"

// noAutoStart is a platform without a login entry.
type noAutoStart struct{}

// Enabled implements onboarding.AutoStartReader.
func (noAutoStart) Enabled() (bool, error) { return false, nil }

// provideAutoStartReader reports that nothing starts at login.
func provideAutoStartReader() (onboardingdomain.AutoStartReader, error) { return noAutoStart{}, nil }
