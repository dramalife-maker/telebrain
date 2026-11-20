// Package query holds read use cases shared by several features.
package query

import (
	"context"
	"errors"
	"fmt"
	"strings"

	settingsdomain "telebrain/domain/settings"
)

// DefaultTimezone is used while no settings are stored.
const DefaultTimezone = "UTC"

// InvalidSettingsError reports stored settings that cannot be used.
type InvalidSettingsError struct {
	Reason string
}

// Error implements error.
func (err *InvalidSettingsError) Error() string { return "設定無效：" + err.Reason }

// IsInvalidSettings reports whether err is an InvalidSettingsError.
func IsInvalidSettings(err error) bool {
	var invalid *InvalidSettingsError
	return errors.As(err, &invalid)
}

// GetTimezone returns the scheduler timezone of the stored settings.
type GetTimezone struct {
	repository settingsdomain.Repository
}

// NewGetTimezone creates the query.
func NewGetTimezone(repository settingsdomain.Repository) *GetTimezone {
	return &GetTimezone{repository: repository}
}

// Handle returns UTC when no settings exist and *InvalidSettingsError when the stored ones are unusable.
func (query *GetTimezone) Handle(ctx context.Context) (string, error) {
	result, err := query.repository.Load(ctx)
	if err != nil {
		return "", fmt.Errorf("load settings: %w", err)
	}
	switch result.State {
	case settingsdomain.LoadStateLoaded:
		return result.Config.Scheduler.Timezone, nil
	case settingsdomain.LoadStateInvalid:
		return "", &InvalidSettingsError{Reason: result.Reason}
	default:
		return DefaultTimezone, nil
	}
}

// GetExternalDestination returns the name of the external todo destination of the inbox, or nil.
type GetExternalDestination struct {
	repository settingsdomain.Repository
}

// NewGetExternalDestination creates the query.
func NewGetExternalDestination(repository settingsdomain.Repository) *GetExternalDestination {
	return &GetExternalDestination{repository: repository}
}

// Handle returns the destination name when the inbox writes todos to an external MCP service.
func (query *GetExternalDestination) Handle(ctx context.Context) (*string, error) {
	result, err := query.repository.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if result.State != settingsdomain.LoadStateLoaded || result.Config.Inbox.TodoDestination != settingsdomain.TodoDestinationMCPAgent {
		return nil, nil
	}
	name := strings.TrimSpace(result.Config.Inbox.TodoMCPName)
	if name == "" {
		return nil, nil
	}
	return &name, nil
}
