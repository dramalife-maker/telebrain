package scheduler

import "sync/atomic"

// Activity counts the agent runs in progress of every scheduler it is given to.
type Activity struct {
	schedules, followups atomic.Int32
}

// NewActivity creates an activity with nothing running.
func NewActivity() *Activity { return &Activity{} }

// Running tells whether an agent schedule and whether a followup is running.
func (activity *Activity) Running() (schedule, followup bool) {
	return activity.schedules.Load() > 0, activity.followups.Load() > 0
}

// count marks one run of counter as in progress until the returned function is called.
func count(counter *atomic.Int32) (done func()) {
	counter.Add(1)
	return func() { counter.Add(-1) }
}
