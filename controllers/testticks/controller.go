// Package testticks serves the routes that run one background tick on demand; the contract tests use them in place of
// waiting for the timers. The routes exist only when TELEBRAIN_TEST_TICK_TRIGGERS is 1.
package testticks

import (
	"context"

	"telebrain/controllers/handler"
	"telebrain/domain/heartbeat"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

// Paths of the tick routes.
const (
	AdvicePath    = "/test/tick/advice"
	HeartbeatPath = "/test/tick/heartbeat"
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

// Heartbeat is the heartbeat the route ticks once.
type Heartbeat interface {
	// TickNow does one tick; running is false when the brain, and with it the heartbeat, is not running.
	TickNow(ctx context.Context) (result heartbeat.Result, running bool)
}

// Controller runs one tick per request, through the function the timer calls.
type Controller struct {
	// Enabled is true when the routes are registered.
	Enabled  bool
	advice   Advice
	beat     Heartbeat
	settings settingsdomain.Repository
	runtime  runtimedomain.StatusProvider
}

// NewController creates the controller.
func NewController(enabled bool, advice Advice, beat Heartbeat, settings settingsdomain.Repository, runtime runtimedomain.StatusProvider) *Controller {
	return &Controller{Enabled: enabled, advice: advice, beat: beat, settings: settings, runtime: runtime}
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

// Heartbeat runs one heartbeat tick, through the function the timer calls, and reports how it ended; the answer is
// always 200.
func (controller *Controller) Heartbeat(req *handler.EmptyRequest) (any, error) {
	result, running := controller.beat.TickNow(req.Ctx.Context())
	if !running {
		return skipped("heartbeat_unavailable"), nil
	}
	switch result.Status {
	case heartbeat.ConfigUnavailable:
		return fiber.Map{"status": "error", "reason": reasonConfig}, nil
	}
	switch result.Tick {
	case heartbeat.Disabled:
		return skipped("disabled"), nil
	case heartbeat.OutsideActiveHours:
		return skipped("outside_active_hours"), nil
	case heartbeat.EmptyChecklist:
		return skipped("empty_checklist"), nil
	case heartbeat.DailyCapReached:
		return skipped("daily_cap_reached"), nil
	}
	outcomes := map[heartbeat.Outcome]string{heartbeat.Silent: "silent", heartbeat.Delivered: "delivered", heartbeat.Failed: "failed", heartbeat.Busy: "busy", heartbeat.PartlyDelivered: "partly_delivered"}
	return fiber.Map{"status": "ran", "outcome": outcomes[result.Turn]}, nil
}
