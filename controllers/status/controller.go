// Package status serves GET /api/status.
package status

import (
	"telebrain/controllers/handler"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"
	"telebrain/environment"
)

// Controller reports the runtime mode.
type Controller struct {
	provider runtimedomain.StatusProvider
}

// NewController creates the controller.
func NewController(provider runtimedomain.StatusProvider) *Controller {
	return &Controller{provider: provider}
}

// Response is the body of GET /api/status.
type Response struct {
	OK                   bool        `json:"ok"`
	Mode                 entity.Mode `json:"mode"`
	Reason               *string     `json:"reason"`
	Version              string      `json:"version"`
	UptimeSeconds        int64       `json:"uptime_seconds"`
	SettingsPendingApply bool        `json:"settings_pending_apply"`
	// OccupiedPort is the port that kept the runtime from starting, null otherwise.
	OccupiedPort *uint16 `json:"occupied_port"`
	// StartupComplete is true once running mode has started every component and sent its greeting.
	StartupComplete bool `json:"startup_complete"`
}

// Get returns the mode, version and uptime.
func (controller *Controller) Get(*handler.EmptyRequest) (Response, error) {
	snapshot := controller.provider.Snapshot()
	return Response{
		OK:                   true,
		Mode:                 snapshot.Mode,
		Reason:               snapshot.Reason,
		Version:              environment.Version(),
		UptimeSeconds:        snapshot.UptimeSeconds,
		SettingsPendingApply: snapshot.SettingsPendingApply,
		OccupiedPort:         snapshot.OccupiedPort,
		StartupComplete:      snapshot.StartupComplete,
	}, nil
}
