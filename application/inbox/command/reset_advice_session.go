package command

import (
	"context"

	"telebrain/domain/inbox"
)

// ResetAdviceSession forgets the brain session of an advice. The discussion, the suggestion, the answers and the pending
// proposal stay.
type ResetAdviceSession struct {
	advice   inbox.AdviceRepository
	sessions inbox.AdviceSessionEraser
	port     inbox.DiscussionPort
}

// NewResetAdviceSession creates the command.
func NewResetAdviceSession(advice inbox.AdviceRepository, sessions inbox.AdviceSessionEraser, port inbox.DiscussionPort) *ResetAdviceSession {
	return &ResetAdviceSession{advice: advice, sessions: sessions, port: port}
}

// Handle forgets the session, if there is one; inbox.ErrAdviceNotFound, or inbox.ErrAdviceBusy while it is answering.
func (command *ResetAdviceSession) Handle(ctx context.Context, id int64) error {
	if _, err := command.advice.Get(ctx, id); err != nil {
		return err
	}
	idle, err := command.port.WhileIdle(id, func() error { return command.sessions.DeleteSession(ctx, id) })
	if err != nil {
		return err
	}
	if !idle {
		return inbox.ErrAdviceBusy
	}
	return nil
}
