package onboarding

import (
	"context"
	"errors"
)

// ErrNoSettings means no settings are stored, so there is nowhere to keep a dismissal.
var ErrNoSettings = errors.New("no settings are stored")

// DismissalRepository stores whether the operator dismissed the checklist on the Overview. It is no part of the
// settings: saving them keeps it.
type DismissalRepository interface {
	// Dismissed reports the stored dismissal, false while no settings are stored.
	Dismissed(ctx context.Context) (bool, error)
	// Dismiss stores the dismissal and writes nothing when it is stored already. It is ErrNoSettings while no
	// settings are stored.
	Dismiss(ctx context.Context) error
}
