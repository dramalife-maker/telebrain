// Package status serves GET /api/status.
package status

import (
	runtimedomain "telebrain/domain/runtime"
	"telebrain/environment"

	"github.com/gofiber/fiber/v2"
)

// Controller reports the runtime mode.
type Controller struct {
	provider runtimedomain.StatusProvider
}

// NewController creates the controller.
func NewController(provider runtimedomain.StatusProvider) *Controller {
	return &Controller{provider: provider}
}

// Get returns the mode, version and uptime.
func (controller *Controller) Get(ctx *fiber.Ctx) error {
	snapshot := controller.provider.Snapshot()
	return ctx.JSON(fiber.Map{
		"ok":                     true,
		"mode":                   snapshot.Mode,
		"reason":                 snapshot.Reason,
		"version":                environment.Version(),
		"uptime_seconds":         snapshot.UptimeSeconds,
		"settings_pending_apply": snapshot.SettingsPendingApply,
	})
}
