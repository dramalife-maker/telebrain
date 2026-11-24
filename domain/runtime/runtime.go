// Package runtime describes the process-level mode the settings and status APIs report.
package runtime

import "telebrain/entity"

// Snapshot is the state GET /api/status reports.
type Snapshot struct {
	Mode                 entity.Mode
	Reason               *string
	UptimeSeconds        int64
	SettingsPendingApply bool
}

// StatusProvider returns the current Snapshot.
type StatusProvider interface {
	Snapshot() Snapshot
}
