// Package status serves GET /api/status.
package status

import (
	"context"

	"telebrain/controllers/handler"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"
	"telebrain/environment"
)

// Controller reports the runtime mode.
type Controller struct {
	provider runtimedomain.StatusProvider
	updates  Updates
}

// Updates tells whether there is a newer version to tell the operator about.
type Updates interface {
	Available(ctx context.Context) bool
}

// WithUpdates makes the status tell about newer versions and returns the controller.
func (controller *Controller) WithUpdates(updates Updates) *Controller {
	controller.updates = updates
	return controller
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
	// UpdateAvailable is true while there is a newer version that was not skipped.
	UpdateAvailable bool `json:"updateAvailable"`
	// MiniApp is the listener of the Telegram Mini App: whether it is switched on, where it listens, why it did not start.
	MiniApp MiniAppResponse `json:"miniapp"`
	// MCPGateway is the listener of the external MCP gateway, in the same terms as MiniApp.
	MCPGateway GatewayResponse `json:"mcp_gateway"`
}

// GatewayResponse is the external MCP gateway part of the status.
type GatewayResponse struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Address string `json:"address"`
	Error   string `json:"error"`
}

// MiniAppResponse is the Mini App part of the status.
type MiniAppResponse struct {
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Address string `json:"address"`
	Error   string `json:"error"`
}

// Get returns the mode, version and uptime.
func (controller *Controller) Get(request *handler.EmptyRequest) (Response, error) {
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
		UpdateAvailable:      controller.updates != nil && controller.updates.Available(request.Ctx.Context()),
		MiniApp:              MiniAppResponse{Enabled: snapshot.MiniApp.Enabled, Running: snapshot.MiniApp.Address != "", Address: snapshot.MiniApp.Address, Error: snapshot.MiniApp.Error},
		MCPGateway:           GatewayResponse{Enabled: snapshot.MCPGateway.Enabled, Running: snapshot.MCPGateway.Address != "", Address: snapshot.MCPGateway.Address, Error: snapshot.MCPGateway.Error},
	}, nil
}
