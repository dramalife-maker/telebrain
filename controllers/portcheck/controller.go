// Package portcheck serves the port check of the settings page.
package portcheck

import (
	"telebrain/controllers/handler"

	errorpkg "pkg/error"
)

const maxPort = 65535

// Ports tells which ports are free on the loopback address.
type Ports interface {
	// IsPortAvailable reports whether 127.0.0.1:port can be bound right now.
	IsPortAvailable(port uint16) bool
	// IsServedPort reports whether port is the one the console is served at.
	IsServedPort(port uint16) bool
}

// Controller handles POST /settings/api/check-port.
type Controller struct {
	ports Ports
}

// NewController creates the controller.
func NewController(ports Ports) *Controller { return &Controller{ports: ports} }

// Request is the body of POST /settings/api/check-port; only the port matters, the process listens on the loopback
// address whatever host the settings name.
type Request struct {
	Port *int `json:"port"`
}

// Response is the body of POST /settings/api/check-port.
type Response struct {
	Available bool `json:"available"`
}

// Check says whether the port can be used: the port the console is served at counts as free.
func (controller *Controller) Check(req *handler.BodyRequest[Request]) error {
	if req.Body.Port == nil || *req.Body.Port < 0 || *req.Body.Port > maxPort {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("請求無法解析")
	}
	port := uint16(*req.Body.Port)
	return req.Ctx.JSON(Response{Available: controller.ports.IsServedPort(port) || controller.ports.IsPortAvailable(port)})
}
