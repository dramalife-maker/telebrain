package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"

	settingsdomain "telebrain/domain/settings"
)

// RunTokenPrefix starts every run token; a bearer token with it is never the token of the resident brain.
const RunTokenPrefix = settingsdomain.ReservedTokenPrefix

const runTokenBytes = 32

// Run is a short-lived agent run the MCP endpoint serves with a reduced set of tools.
type Run struct {
	// FollowupID is the followup the run works on; 0 for a scheduled run.
	FollowupID int64
}

// RunRegistry issues the credentials of the short-lived agent sessions of schedules and followups. A run token is made
// when the run starts and revoked when it ends; the endpoint offers the session behind it only the tools of its run.
type RunRegistry struct {
	mutex sync.Mutex
	runs  map[string]Run
}

// NewRunRegistry creates a registry with no run.
func NewRunRegistry() *RunRegistry { return &RunRegistry{runs: map[string]Run{}} }

// BeginScheduled issues the token of a scheduled agent run; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginScheduled() (token string, end func()) {
	return registry.begin(Run{})
}

// BeginFollowup issues the token of the run of followup id; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginFollowup(id int64) (token string, end func()) {
	return registry.begin(Run{FollowupID: id})
}

func (registry *RunRegistry) begin(run Run) (string, func()) {
	random := make([]byte, runTokenBytes)
	if _, err := rand.Read(random); err != nil {
		panic("no randomness for a run token: " + err.Error())
	}
	token := RunTokenPrefix + hex.EncodeToString(random)
	registry.mutex.Lock()
	registry.runs[token] = run
	registry.mutex.Unlock()
	return token, func() {
		registry.mutex.Lock()
		delete(registry.runs, token)
		registry.mutex.Unlock()
	}
}

// Known reports whether token is the token of a run in progress.
func (registry *RunRegistry) Known(token string) bool {
	_, isKnown := registry.lookup(token)
	return isKnown
}

func (registry *RunRegistry) lookup(token string) (Run, bool) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	run, isKnown := registry.runs[token]
	return run, isKnown
}

// bearerOf is the token of an Authorization header value; "" when it is not a bearer one.
func bearerOf(header string) string {
	token, isBearer := strings.CutPrefix(header, "Bearer ")
	if !isBearer {
		return ""
	}
	return token
}
