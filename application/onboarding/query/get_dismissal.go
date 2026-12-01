package query

import (
	"context"

	onboardingdomain "telebrain/domain/onboarding"
)

// GetDismissal reads whether the operator dismissed the checklist on the Overview.
type GetDismissal struct {
	dismissals onboardingdomain.DismissalRepository
}

// NewGetDismissal creates the query.
func NewGetDismissal(dismissals onboardingdomain.DismissalRepository) *GetDismissal {
	return &GetDismissal{dismissals: dismissals}
}

// Handle reads the stored dismissal.
func (query *GetDismissal) Handle(ctx context.Context) (bool, error) {
	return query.dismissals.Dismissed(ctx)
}
