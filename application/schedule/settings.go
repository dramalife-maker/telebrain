// Package scheduling holds what the schedule use cases share: the settings they read.
package scheduling

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"
)

// ErrSetupIncomplete is scheduling before the settings were saved.
var ErrSetupIncomplete = errors.New("尚未完成設定")

// InvalidSettingsError is scheduling with settings that cannot start the runtime.
type InvalidSettingsError struct{ Reason string }

// Error implements error.
func (err *InvalidSettingsError) Error() string { return "設定無效：" + err.Reason }

// SettingsReader reads the scheduling settings from the stored settings on every call.
type SettingsReader struct {
	repository settingsdomain.Repository
}

// NewSettingsReader creates the reader.
func NewSettingsReader(repository settingsdomain.Repository) *SettingsReader {
	return &SettingsReader{repository: repository}
}

// Handle returns the scheduler settings; settings that are missing are ErrSetupIncomplete and settings that are
// invalid an *InvalidSettingsError.
func (reader *SettingsReader) Handle(ctx context.Context) (schedule.Settings, error) {
	result, err := reader.repository.Load(ctx)
	if err != nil {
		return schedule.Settings{}, fmt.Errorf("load settings: %w", err)
	}
	switch result.State {
	case settingsdomain.LoadStateEmpty:
		return schedule.Settings{}, ErrSetupIncomplete
	case settingsdomain.LoadStateInvalid:
		return schedule.Settings{}, &InvalidSettingsError{Reason: result.Reason}
	}
	config := result.Config
	settings := schedule.Settings{
		PollInterval: time.Duration(config.Scheduler.PollIntervalSeconds) * time.Second,
		MaxLateness:  time.Duration(config.Scheduler.MaxLatenessMinutes) * time.Minute,
	}
	for name, agent := range config.Agents {
		settings.ConfiguredAgents = append(settings.ConfiguredAgents, name)
		if agent.Enabled {
			settings.Agents = append(settings.Agents, name)
		}
	}
	slices.Sort(settings.Agents)
	slices.Sort(settings.ConfiguredAgents)
	for chatID, access := range config.Chat.Allowed {
		if access.IsCoworker() {
			settings.CoworkerChats = append(settings.CoworkerChats, chatID)
			continue
		}
		settings.AllowedChats = append(settings.AllowedChats, chatID)
	}
	return settings, nil
}

// SettingsSource is what the use cases need from SettingsReader; a test supplies its own.
type SettingsSource interface {
	Handle(ctx context.Context) (schedule.Settings, error)
}
