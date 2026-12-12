package heartbeat

// Outcome is how a heartbeat turn ended.
type Outcome int

// Outcomes of a heartbeat turn.
const (
	// Silent is a turn whose reply stays unsent: HEARTBEAT_OK, or no reply at all.
	Silent Outcome = iota
	// Delivered is a turn whose reply was sent to the home.
	Delivered
	// Failed is a turn that could not run or deliver; the failure is only logged.
	Failed
	// Busy is a turn that was not started because the previous heartbeat was still running.
	Busy
	// PartlyDelivered is a turn whose reply text was sent to the home and some of whose files were not; it counts as
	// delivered, and the files that failed are only logged.
	PartlyDelivered
)

// TickOutcome is what one tick did.
type TickOutcome int

// Outcomes of a tick.
const (
	// Disabled is a tick with the heartbeat switched off.
	Disabled TickOutcome = iota
	// OutsideActiveHours is a tick outside the active hours.
	OutsideActiveHours
	// EmptyChecklist is a tick whose checklist file is missing or has nothing to check.
	EmptyChecklist
	// Ran is a tick that ran a turn; the Outcome says how it ended.
	Ran
	// DailyCapReached is a tick on a day that already has DailyCap delivered messages.
	DailyCapReached
)

// Status is how a request for a tick ended.
type Status int

// Statuses of a tick request.
const (
	// Ticked is a tick that was done: see TickOutcome.
	Ticked Status = iota
	// ConfigUnavailable is a tick that could not load the settings.
	ConfigUnavailable
)

// Result is the result of one tick request.
type Result struct {
	Status Status
	Tick   TickOutcome
	// Turn is the end of the turn when Tick is Ran.
	Turn Outcome
}
