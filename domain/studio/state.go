package studio

// State is what a studio is doing, derived from its status and open sessions and never stored.
type State string

// States of a studio: no worker runs, a worker runs, a worker is blocked, or the studio is paused.
const (
	StateIdle    State = "idle"
	StateWorking State = "working"
	StateStuck   State = "stuck"
	StatePaused  State = "paused"
)

// StateOf is the state of a studio with the status, whose sessions that have not ended are open. A paused studio is
// paused; otherwise a blocked worker or sub-worker makes it stuck and a running one working. The PM does not count.
func StateOf(status Status, open []Session) State {
	if status == StatusPaused {
		return StatePaused
	}
	state := StateIdle
	for _, session := range open {
		if session.Role != RoleWorker {
			continue
		}
		switch session.Status {
		case SessionBlocked:
			return StateStuck
		case SessionRunning:
			state = StateWorking
		}
	}
	return state
}

// RunningTasks is the number of tasks of which a worker or sub-worker among open is running.
func RunningTasks(open []Session) int {
	tasks := map[int64]bool{}
	for _, session := range open {
		if session.Role == RoleWorker && session.Status == SessionRunning && session.TaskID != nil {
			tasks[*session.TaskID] = true
		}
	}
	return len(tasks)
}
