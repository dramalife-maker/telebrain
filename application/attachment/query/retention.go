// Package query holds the read use cases of the downloaded documents.
package query

import (
	"context"
	"errors"
	"fmt"
	"time"

	settingsdomain "telebrain/domain/settings"
)

// ErrNoSettings is the retention asked for before usable settings were saved.
var ErrNoSettings = errors.New("settings are not saved yet or invalid")

// GetRetention reads how long downloaded files are kept from the stored settings on every call.
type GetRetention struct {
	repository settingsdomain.Repository
}

// NewGetRetention creates the query.
func NewGetRetention(repository settingsdomain.Repository) *GetRetention {
	return &GetRetention{repository: repository}
}

// Handle returns the retention period; settings that are missing or invalid give ErrNoSettings.
func (query *GetRetention) Handle(ctx context.Context) (time.Duration, error) {
	result, err := query.repository.Load(ctx)
	if err != nil {
		return 0, fmt.Errorf("load settings: %w", err)
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return 0, ErrNoSettings
	}
	return time.Duration(result.Config.Brain.DocDownloadRetentionHours) * time.Hour, nil
}
