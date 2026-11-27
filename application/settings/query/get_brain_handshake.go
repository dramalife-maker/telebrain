package query

import (
	"context"

	settingsdomain "telebrain/domain/settings"
)

// GetBrainHandshake tries the initialization of the CLI of one brain profile.
type GetBrainHandshake struct {
	probe settingsdomain.BrainProbe
}

// NewGetBrainHandshake creates the query.
func NewGetBrainHandshake(probe settingsdomain.BrainProbe) *GetBrainHandshake {
	return &GetBrainHandshake{probe: probe}
}

// Handle returns nil when the handshake succeeded; see settings.BrainProbe.Handshake for the errors.
func (query *GetBrainHandshake) Handle(ctx context.Context, profile settingsdomain.ProfileName) error {
	return query.probe.Handshake(ctx, profile)
}
