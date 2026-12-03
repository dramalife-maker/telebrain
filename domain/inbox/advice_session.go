package inbox

import "context"

// AdviceSession is the brain session of one advice: the agent and the agent session id its next turn resumes.
type AdviceSession struct {
	Agent     string
	SessionID string
}

// AdviceSessionStore keeps the brain session of each advice, at most one per advice.
type AdviceSessionStore interface {
	// LoadSession returns the session of an advice that is not resolved; found is false when there is none.
	LoadSession(ctx context.Context, adviceID int64) (session AdviceSession, found bool, err error)
	// SaveSession replaces the session of the advice; the agent and the session id must not be blank.
	SaveSession(ctx context.Context, adviceID int64, session AdviceSession) error
}
