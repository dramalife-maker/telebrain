package setup

import (
	"errors"

	settingscommand "telebrain/application/settings/command"
	"telebrain/controllers/handler"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

const noPortConflictMessage = "目前沒有 port 衝突"

// UseFreePortResponse is the body of a successful POST /settings/api/setup/use-free-port.
type UseFreePortResponse struct {
	OK   bool   `json:"ok"`
	Port uint16 `json:"port"`
}

// UseFreePort stores a free MCP port in place of the occupied one and applies the settings. As with apply, settings
// that cannot start the runtime are HTTP 200 with ok false.
func (controller *Controller) UseFreePort(req *handler.EmptyRequest) error {
	port, err := controller.freePort.Handle(req.Ctx.Context())
	switch {
	case err == nil:
		return req.Ctx.JSON(UseFreePortResponse{OK: true, Port: port})
	case errors.Is(err, settingscommand.ErrNoPortConflict):
		return req.Ctx.Status(fiber.StatusConflict).JSON(FailureResponse{Error: noPortConflictMessage})
	case errors.Is(err, settingscommand.ErrNoFreePort):
		return req.Ctx.Status(fiber.StatusConflict).JSON(FailureResponse{Error: settingsdomain.NoFreePortMessage()})
	default:
		return req.Ctx.JSON(FailureResponse{Error: err.Error()})
	}
}
