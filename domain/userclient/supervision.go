package userclient

import "strings"

// DefaultFailureBudget is how many failures in a row, the first included, a session may have.
const DefaultFailureBudget = 3

// Event is what a supervisor says about the latest result.
type Event int

// Supervision events.
const (
	// Recovered is a success: the count starts over and nothing is alerted.
	Recovered Event = iota
	// Transient is a failure inside the budget.
	Transient
	// Exhausted is a failure that used up the budget: the inbox is disabled, one alert goes out and the settings
	// page asks for a new login.
	Exhausted
)

// Supervisor counts the failures of a session in a row against a budget.
type Supervisor struct {
	failures int
	budget   int
}

// NewSupervisor creates a supervisor; a budget below 1 is 1.
func NewSupervisor(budget int) *Supervisor { return &Supervisor{budget: max(budget, 1)} }

// Failures is the number of failures in a row.
func (supervisor *Supervisor) Failures() int { return supervisor.failures }

// Success records a success.
func (supervisor *Supervisor) Success() Event {
	supervisor.failures = 0
	return Recovered
}

// Failure records a failure.
func (supervisor *Supervisor) Failure() Event {
	supervisor.failures++
	if supervisor.failures >= supervisor.budget {
		return Exhausted
	}
	return Transient
}

// ShouldReceive reports whether the receive task may run: the user client is configured, the session file is valid
// and the credentials are complete.
func ShouldReceive(configured bool, apiID *int32, apiHash string, sessionValid bool) bool {
	if !configured || !sessionValid || apiID == nil || *apiID <= 0 {
		return false
	}
	return strings.TrimSpace(apiHash) != ""
}
