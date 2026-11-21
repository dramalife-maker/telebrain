package query

import (
	"context"

	settingsdomain "telebrain/domain/settings"
)

// SchedulerTimezone reads the time zone of the scheduler from the stored settings.
type SchedulerTimezone struct {
	repository settingsdomain.Repository
}

var _ TimezoneSource = (*SchedulerTimezone)(nil)

// NewSchedulerTimezone creates the source.
func NewSchedulerTimezone(repository settingsdomain.Repository) *SchedulerTimezone {
	return &SchedulerTimezone{repository: repository}
}

// Timezone returns the configured time zone name, or empty when the settings are missing, invalid or unreadable.
func (source *SchedulerTimezone) Timezone(ctx context.Context) string {
	result, err := source.repository.Load(ctx)
	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		return ""
	}
	return result.Config.Scheduler.Timezone
}
