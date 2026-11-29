package query

import (
	"context"

	settingsdomain "telebrain/domain/settings"
)

// ListBrainProfiles lists the brains the first-run setup offers with their state on this machine.
type ListBrainProfiles struct {
	probe settingsdomain.BrainProbe
}

// NewListBrainProfiles creates the query.
func NewListBrainProfiles(probe settingsdomain.BrainProbe) *ListBrainProfiles {
	return &ListBrainProfiles{probe: probe}
}

// Handle detects the profiles; no CLI is started.
func (query *ListBrainProfiles) Handle(ctx context.Context) []settingsdomain.BrainProfile {
	return query.probe.Detect(ctx)
}
