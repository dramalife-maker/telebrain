// Package testticks serves the routes that run one background tick on demand; the contract tests use them in place of
// waiting for the timers. The routes exist only when TELEBRAIN_TEST_TICK_TRIGGERS is 1.
package testticks

import (
	"context"

	"telebrain/controllers/handler"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

// Paths of the tick routes.
const (
	AdvicePath = "/test/tick/advice"
)

// Reasons a tick did not run.
const (
	reasonUnavailable = "advice_runner_unavailable"
	reasonDisabled    = "advice_disabled"
	reasonInactive    = "inbox_inactive"
	reasonConfig      = "config_unavailable"
	reasonFailed      = "advice_tick_failed"
)

// Advice is the proactive advice the route runs once.
type Advice interface {
	// InboxActive says whether the inbox is active for the configuration.
	InboxActive(config settingsdomain.InboxConfig) bool
	// Tick runs every stage once and returns how many suggestions it delivered.
	Tick(ctx context.Context, config settingsdomain.Config) (int, error)
}

// Controller runs one tick per request, through the function the timer calls.
type Controller struct {
	// Enabled is true when the routes are registered.
	Enabled  bool
	advice   Advice
	settings settingsdomain.Repository
	runtime  runtimedomain.StatusProvider
}

// NewController creates the controller.
func NewController(enabled bool, advice Advice, settings settingsdomain.Repository, runtime runtimedomain.StatusProvider) *Controller {
	return &Controller{Enabled: enabled, advice: advice, settings: settings, runtime: runtime}
}

func skipped(reason string) fiber.Map { return fiber.Map{"status": "skipped", "reason": reason} }

// Advice runs one advice tick and reports whether it ran; the answer is always 200.
func (controller *Controller) Advice(req *handler.EmptyRequest) (any, error) {
	if controller.runtime.Snapshot().Mode != entity.ModeRunning {
		return skipped(reasonUnavailable), nil
	}
	ctx := req.Ctx.Context()
	result, err := controller.settings.Load(ctx)
	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		return fiber.Map{"status": "error", "reason": reasonConfig}, nil
	}
	switch {
	case !result.Config.Inbox.AdviceEnabled:
		return skipped(reasonDisabled), nil
	case !controller.advice.InboxActive(result.Config.Inbox):
		return skipped(reasonInactive), nil
	}
	delivered, err := controller.advice.Tick(ctx, result.Config)
	if err != nil {
		return fiber.Map{"status": "error", "reason": reasonFailed, "message": err.Error()}, nil
	}
	return fiber.Map{"status": "ran", "batches": delivered}, nil
}
