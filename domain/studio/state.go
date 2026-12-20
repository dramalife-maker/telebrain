package studio

import "slices"

// State is what a studio is doing, derived from its status and open sessions and never stored.
type State string

// States of a studio: no worker is in a turn, one is, or the studio is paused.
const (
	StateIdle    State = "idle"
	StateWorking State = "working"
	StatePaused  State = "paused"
)

// StateOf is the state of a studio with the status, whose sessions that have not ended are open. A paused studio is
// paused; otherwise a worker or sub-worker in a turn makes it working. The PM does not count.
func StateOf(status Status, open []Session) State {
	if status == StatusPaused {
		return StatePaused
	}
	if slices.ContainsFunc(open, inTurn) {
		return StateWorking
	}
	return StateIdle
}

// inTurn reports whether the session is a worker or sub-worker in a turn; a blocked one has not ended its turn.
func inTurn(session Session) bool {
	return session.Role == RoleWorker && (session.Status == SessionRunning || session.Status == SessionBlocked)
}

// RunningTasks is the number of tasks of which a worker or sub-worker among open is in a turn.
func RunningTasks(open []Session) int {
	tasks := map[int64]bool{}
	for _, session := range open {
		if inTurn(session) && session.TaskID != nil {
			tasks[*session.TaskID] = true
		}
	}
	return len(tasks)
}
