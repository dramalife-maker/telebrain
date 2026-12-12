// Package runtime describes the process-level mode the settings and status APIs report.
package runtime

import "telebrain/entity"

// Snapshot is the state GET /api/status reports.
type Snapshot struct {
	Mode                 entity.Mode
	Reason               *string
	UptimeSeconds        int64
	SettingsPendingApply bool
	// OccupiedPort is the configured port that could not be bound when that is why the process is in setup mode;
	// nil otherwise.
	OccupiedPort *uint16
	// StartupComplete is true once running mode has started every component and sent its greeting; Mode is running
	// from before that.
	StartupComplete bool
	// MiniApp is the state of the listener of the Telegram Mini App.
	MiniApp MiniAppStatus
	// MCPGateway is the state of the listener of the external MCP gateway.
	MCPGateway GatewayStatus
}

// GatewayStatus is whether the listener of the external MCP gateway was asked for and where it stands.
type GatewayStatus struct {
	// Enabled is true while the settings in effect switch the gateway on.
	Enabled bool
	// Address is where it listens, empty unless it does.
	Address string
	// Error is why it could not start, empty unless that happened.
	Error string
}

// MiniAppStatus is whether the Mini App listener was asked for and where it stands.
type MiniAppStatus struct {
	// Enabled is true while the settings in effect switch the Mini App on.
	Enabled bool
	// Address is where it listens, empty unless it does.
	Address string
	// Error is why it could not start, empty unless that happened.
	Error string
}

// StatusProvider returns the current Snapshot.
type StatusProvider interface {
	Snapshot() Snapshot
}
