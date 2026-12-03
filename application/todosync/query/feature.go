package query

import (
	"context"
	"fmt"

	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/todosync"
)

// FeatureSwitch reads the stored setting features.todo_sync on every call, so a saved change takes effect at once.
type FeatureSwitch struct {
	settings settingsdomain.Repository
}

var _ todosync.FeatureSwitch = (*FeatureSwitch)(nil)

// NewFeatureSwitch creates the switch.
func NewFeatureSwitch(settings settingsdomain.Repository) *FeatureSwitch {
	return &FeatureSwitch{settings: settings}
}

// Enabled implements todosync.FeatureSwitch; there is no setting, so the sync is off, while no usable settings are
// stored.
func (feature *FeatureSwitch) Enabled(ctx context.Context) (bool, error) {
	result, err := feature.settings.Load(ctx)
	if err != nil {
		return false, fmt.Errorf("load settings: %w", err)
	}
	return result.State == settingsdomain.LoadStateLoaded && result.Config.Features.TodoSync, nil
}
