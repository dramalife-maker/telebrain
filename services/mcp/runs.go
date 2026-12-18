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

// Run is an agent session the MCP endpoint serves with a reduced set of tools.
type Run struct {
	// FollowupID is the followup the run works on; 0 for a scheduled run and for a discussion.
	FollowupID int64
	// Discussion marks a turn that discusses an inbox advice, and AdviceID is that advice.
	Discussion bool
	AdviceID   int64
	// Coworker, when set, marks a session of a coworker group.
	Coworker *CoworkerRun
	// Heartbeat marks a heartbeat run, and Briefing the run of the daily briefing among them.
	Heartbeat, Briefing bool
	// StudioPM, StudioWorker and StudioSubWorker, when set, mark a session of a studio and bind its tools.
	StudioPM        *StudioPMRun
	StudioWorker    *StudioWorkerRun
	StudioSubWorker *StudioSubWorkerRun
}

// RunRegistry issues the credentials of the agent sessions that get fewer tools than the resident brain: the runs of
// schedules and followups and the turns of advice discussions. A token is made when the run starts and revoked when it
// ends; the endpoint offers the session behind it only the tools of its run.
type RunRegistry struct {
	mutex sync.Mutex
	runs  map[string]Run
	// results are the results followup_complete accepted that the scheduler has not taken yet, by followup id.
	results map[int64]string
}

// NewRunRegistry creates a registry with no run.
func NewRunRegistry() *RunRegistry {
	return &RunRegistry{runs: map[string]Run{}, results: map[int64]string{}}
}

// BeginScheduled issues the token of a scheduled agent run; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginScheduled() (token string, end func()) {
	return registry.begin(Run{})
}

// BeginHeartbeat issues the token of a heartbeat run; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginHeartbeat() (token string, end func()) {
	return registry.begin(Run{Heartbeat: true})
}

// BeginBriefing issues the token of the heartbeat run of the daily briefing; end revokes it and may be called more
// than once.
func (registry *RunRegistry) BeginBriefing() (token string, end func()) {
	return registry.begin(Run{Heartbeat: true, Briefing: true})
}

// BeginFollowup issues the token of the run of followup id; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginFollowup(id int64) (token string, end func()) {
	registry.mutex.Lock()
	delete(registry.results, id)
	registry.mutex.Unlock()
	return registry.begin(Run{FollowupID: id})
}

// recordResult keeps the result followup_complete accepted for followup id until TakeFollowupResult reads it.
func (registry *RunRegistry) recordResult(id int64, summary string) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	registry.results[id] = summary
}

// TakeFollowupResult returns the result followup_complete accepted for followup id since BeginFollowup, and forgets it.
// The followup itself may be gone by then: handing the result to the brain deletes it.
func (registry *RunRegistry) TakeFollowupResult(id int64) (string, bool) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()
	summary, isRecorded := registry.results[id]
	delete(registry.results, id)
	return summary, isRecorded
}

// BeginDiscussion issues the token of a turn that discusses an advice; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginDiscussion(adviceID int64) (token string, end func()) {
	return registry.begin(Run{Discussion: true, AdviceID: adviceID})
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
