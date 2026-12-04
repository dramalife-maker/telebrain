package settings

import "context"

// UpdatePreferences are the choices of the operator about new versions, kept outside Config.
type UpdatePreferences interface {
	// AutoCheck tells whether new versions are looked for on a schedule; true until it was turned off.
	AutoCheck(ctx context.Context) (bool, error)
	SetAutoCheck(ctx context.Context, isOn bool) error
	// SkippedVersion is the version the operator does not want to be told about; blank is none.
	SkippedVersion(ctx context.Context) (string, error)
	SetSkippedVersion(ctx context.Context, version string) error
}
