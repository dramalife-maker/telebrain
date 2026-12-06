package query

import (
	"context"
	"fmt"

	"telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
)

// AdviceSendFeature reads the stored setting features.advice_send on every call, so a saved change takes effect at once.
type AdviceSendFeature struct {
	settings settingsdomain.Repository
}

var _ inbox.AdviceSendSwitch = (*AdviceSendFeature)(nil)

// NewAdviceSendFeature creates the switch.
func NewAdviceSendFeature(settings settingsdomain.Repository) *AdviceSendFeature {
	return &AdviceSendFeature{settings: settings}
}

// Enabled implements inbox.AdviceSendSwitch; sending is off while no usable settings are stored.
func (feature *AdviceSendFeature) Enabled(ctx context.Context) (bool, error) {
	result, err := feature.settings.Load(ctx)
	if err != nil {
		return false, fmt.Errorf("load settings: %w", err)
	}
	return result.State == settingsdomain.LoadStateLoaded && result.Config.Features.AdviceSend, nil
}
