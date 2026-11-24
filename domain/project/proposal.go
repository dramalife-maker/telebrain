package project

import (
	"context"
	"time"
)

// Proposal is a project the brain asks the user to register. It is never registered by itself: it waits for the user's
// confirmation and, once confirmed, becomes a read-only project.
type Proposal struct {
	Name        string
	Path        string
	Description string
	Reason      string
}

// ProposalRepository stores the proposals.
type ProposalRepository interface {
	// HasPending reports whether a proposal with the name, regardless of letter case, waits for the user.
	HasPending(ctx context.Context, name string) (bool, error)
	// Add stores a pending proposal and returns its id.
	Add(ctx context.Context, proposal Proposal, at time.Time) (int64, error)
}
