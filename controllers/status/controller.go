// Package status serves GET /api/status.
package status

import (
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"
	"telebrain/environment"

	"github.com/gofiber/fiber/v3"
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
}

// Get returns the mode, version and uptime.
func (controller *Controller) Get(fiber.Ctx) (Response, error) {
	snapshot := controller.provider.Snapshot()
	return Response{
		OK:                   true,
		Mode:                 snapshot.Mode,
		Reason:               snapshot.Reason,
		Version:              environment.Version(),
		UptimeSeconds:        snapshot.UptimeSeconds,
		SettingsPendingApply: snapshot.SettingsPendingApply,
	}, nil
}
