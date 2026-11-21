// Package scheduling holds what the schedule use cases share: the settings they read and the projects they look up.
package scheduling

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	projectquery "telebrain/application/project/query"
	projectdomain "telebrain/domain/project"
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
		Timezone:     config.Scheduler.Timezone,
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
	for chatID := range config.Chat.Allowed {
		settings.AllowedChats = append(settings.AllowedChats, chatID)
	}
	return settings, nil
}

// ProjectLookup answers schedule.ProjectLookup from the project use cases.
type ProjectLookup struct {
	find *projectquery.FindProject
	list *projectquery.ListProjects
	get  *projectquery.GetProject
}

var _ schedule.ProjectLookup = (*ProjectLookup)(nil)

// NewProjectLookup creates the lookup.
func NewProjectLookup(find *projectquery.FindProject, list *projectquery.ListProjects, get *projectquery.GetProject) *ProjectLookup {
	return &ProjectLookup{find: find, list: list, get: get}
}

// Find implements schedule.ProjectLookup.
func (lookup *ProjectLookup) Find(ctx context.Context, name string) (int64, bool, error) {
	found, err := lookup.find.Handle(ctx, name)
	if projectdomain.IsNotFound(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return found.ID, true, nil
}

// Names implements schedule.ProjectLookup.
func (lookup *ProjectLookup) Names(ctx context.Context) ([]string, error) {
	listed, err := lookup.list.Handle(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range listed {
		if entry.Enabled {
			names = append(names, entry.Name)
		}
	}
	return names, nil
}

// Exists implements schedule.ProjectLookup.
func (lookup *ProjectLookup) Exists(ctx context.Context, id int64) (bool, error) {
	_, err := lookup.get.Handle(ctx, id)
	if projectdomain.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// SettingsSource is what the use cases need from SettingsReader; a test supplies its own.
type SettingsSource interface {
	Handle(ctx context.Context) (schedule.Settings, error)
}
