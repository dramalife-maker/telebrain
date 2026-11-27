// Package onboarding describes what the next-steps checklist of a new installation is checked against.
package onboarding

// BrainTurns is the outcome of the turns the brain answered users with.
type BrainTurns struct {
	// HasReplied reports whether a reply has been delivered since the first start was saved.
	HasReplied bool
	// Failure is why the latest turn failed; empty when it succeeded or none has failed since the process started.
	Failure string
	// FailedAgent is the agent of the failed turn, empty with an empty Failure.
	FailedAgent string
}

// TurnRecorder is told how every turn of the brain ended.
type TurnRecorder interface {
	// RecordReply is a turn whose reply was delivered.
	RecordReply()
	// RecordFailure is a turn of agent that failed for reason.
	RecordFailure(agent, reason string)
}

// AutoStartReader tells whether the application starts at login.
type AutoStartReader interface {
	Enabled() (bool, error)
}
