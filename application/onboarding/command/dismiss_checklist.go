// Package command changes the state of the next-steps checklist.
package command

import (
	"context"

	onboardingdomain "telebrain/domain/onboarding"
)

// DismissChecklist dismisses the checklist on the Overview.
type DismissChecklist struct {
	dismissals onboardingdomain.DismissalRepository
}

// NewDismissChecklist creates the command.
func NewDismissChecklist(dismissals onboardingdomain.DismissalRepository) *DismissChecklist {
	return &DismissChecklist{dismissals: dismissals}
}

// Handle stores the dismissal; it is onboarding.ErrNoSettings while no settings are stored.
func (command *DismissChecklist) Handle(ctx context.Context) error {
	return command.dismissals.Dismiss(ctx)
}
