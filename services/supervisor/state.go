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
	mutex     sync.Mutex
	mode      entity.Mode
	reason    *string
	startedAt time.Time
	boundPort *uint16
	// started is true once running mode has started every component and sent its greeting.
	started bool
	// occupied is the port that kept the running mode from starting, nil unless that is why setup mode is on.
	occupied   *uint16
	mcpToken   string
	miniApp    runtimedomain.MiniAppStatus
	gateway    runtimedomain.GatewayStatus
	address    string
	onSetup    func(url string)
	onStarted  func()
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
		OccupiedPort:         state.occupied,
		StartupComplete:      state.started,
		MiniApp:              state.miniApp,
		MCPGateway:           state.gateway,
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

// IsServedPort reports whether port is the port the console is served at; it is never free for another listener, and a
// check of it must not count that against it.
func (state *State) IsServedPort(port uint16) bool {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	_, text, err := net.SplitHostPort(state.address)
	return err == nil && text == strconv.Itoa(int(port))
}

// BaseURL is the http address the console is served at, or "" before the first mode has started.
func (state *State) BaseURL() string {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	if state.address == "" {
		return ""
	}
	return "http://" + state.address
}

// OnSetup registers the function that is told the settings URL each time the process enters setup mode.
func (state *State) OnSetup(listener func(url string)) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.onSetup = listener
}

func (state *State) announceSetup(url string) {
	state.mutex.Lock()
	listener := state.onSetup
	state.mutex.Unlock()
	if listener != nil {
		listener(url)
	}
}

// OnStarted registers the function that is told each time running mode has finished starting.
func (state *State) OnStarted(listener func()) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.onStarted = listener
}

// MarkPendingApply records that saved settings are not applied yet.
func (state *State) MarkPendingApply() { state.hasPending.Store(true) }

func (state *State) enterSetup(cause setupCause, address string) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.mode, state.reason, state.boundPort, state.mcpToken, state.startedAt = entity.ModeSetup, &cause.reason, nil, "", time.Now()
	state.address, state.occupied = address, cause.occupiedPort
	state.started, state.miniApp, state.gateway = false, runtimedomain.MiniAppStatus{}, runtimedomain.GatewayStatus{}
}

// setGateway records the state of the listener of the external MCP gateway.
func (state *State) setGateway(status runtimedomain.GatewayStatus) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.gateway = status
}

// setMiniApp records the state of the Mini App listener.
func (state *State) setMiniApp(status runtimedomain.MiniAppStatus) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.miniApp = status
}

// completeStartup records that running mode has finished starting and tells the OnStarted listener.
func (state *State) completeStartup() {
	state.mutex.Lock()
	state.started = true
	listener := state.onStarted
	state.mutex.Unlock()
	if listener != nil {
		listener()
	}
}

func (state *State) enterRunning(port uint16, mcpToken string) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.mode, state.reason, state.boundPort, state.mcpToken, state.startedAt = entity.ModeRunning, nil, &port, mcpToken, time.Now()
	state.address, state.occupied = net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))), nil
	state.started, state.miniApp, state.gateway = false, runtimedomain.MiniAppStatus{}, runtimedomain.GatewayStatus{}
	state.hasPending.Store(false)
}
