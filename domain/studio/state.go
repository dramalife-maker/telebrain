package studio

// State is what a studio is doing, derived from its running sessions and never stored.
type State string

// States of a studio: nothing runs, something runs, or a running session is blocked.
const (
	StateIdle    State = "idle"
	StateWorking State = "working"
	StateStuck   State = "stuck"
)

// StateOf is the state of a studio whose sessions that have not ended are running; a blocked one makes it stuck.
func StateOf(running []Session) State {
	state := StateIdle
	for _, session := range running {
		if session.Status == SessionBlocked {
			return StateStuck
		}
		state = StateWorking
	}
	return state
}
