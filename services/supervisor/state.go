// Package supervisor switches the process between setup and running mode and owns their listeners.
package supervisor

import (
	"context"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"
)

// State is the process-level runtime state shared by the status API and the settings commands.
type State struct {
	mutex      sync.Mutex
	mode       entity.Mode
	reason     *string
	startedAt  time.Time
	boundPort  *uint16
	mcpToken   string
	hasPending atomic.Bool
}

// NewState creates the state in setup mode.
func NewState() *State {
	return &State{mode: entity.ModeSetup, startedAt: time.Now()}
}

// Snapshot returns the current mode for GET /api/status.
func (state *State) Snapshot() runtimedomain.Snapshot {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	return runtimedomain.Snapshot{
		Mode:                 state.mode,
		Reason:               state.reason,
		UptimeSeconds:        int64(time.Since(state.startedAt).Seconds()),
		SettingsPendingApply: state.hasPending.Load(),
	}
}

// BoundPort returns the configured port the process listens on, or nil in setup mode.
func (state *State) BoundPort() *uint16 {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	return state.boundPort
}

// MCPToken returns the bearer token the MCP endpoint accepts, or "" in setup mode.
func (state *State) MCPToken() string {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	return state.mcpToken
}

// IsPortAvailable reports whether 127.0.0.1:port can be bound right now.
func (state *State) IsPortAvailable(port uint16) bool {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

// MarkPendingApply records that saved settings are not applied yet.
func (state *State) MarkPendingApply() { state.hasPending.Store(true) }

func (state *State) enterSetup(reason string) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.mode, state.reason, state.boundPort, state.mcpToken, state.startedAt = entity.ModeSetup, &reason, nil, "", time.Now()
}

func (state *State) enterRunning(port uint16, mcpToken string) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.mode, state.reason, state.boundPort, state.mcpToken, state.startedAt = entity.ModeRunning, nil, &port, mcpToken, time.Now()
	state.hasPending.Store(false)
}
