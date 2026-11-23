package conversation

import (
	"context"
	"sync"

	"telebrain/domain/followup"
	"telebrain/services/brain"
)

// FollowupSetup is what the brain needs to be told the results of finished followups; the zero value tells none.
type FollowupSetup struct {
	// Notices are the results the brain sessions are given at the start of a turn.
	Notices brain.FollowupNotices
	// Notifier hands a finished followup to the brain that is running now; it may be nil.
	Notifier *FollowupNotifier
}

// FollowupNotifier forwards the results of finished followups to the brain that is running now. The brain lives from
// one start of the conversation service to its stop, so the notifier holds the current one and does nothing while
// there is none.
type FollowupNotifier struct {
	mutex  sync.RWMutex
	target followup.Notifier
}

var _ followup.Notifier = (*FollowupNotifier)(nil)

// NewFollowupNotifier creates a notifier with no brain attached.
func NewFollowupNotifier() *FollowupNotifier { return &FollowupNotifier{} }

// Attach makes target the brain that is told; the returned function detaches it again.
func (notifier *FollowupNotifier) Attach(target followup.Notifier) (detach func()) {
	notifier.mutex.Lock()
	notifier.target = target
	notifier.mutex.Unlock()
	return func() {
		notifier.mutex.Lock()
		defer notifier.mutex.Unlock()
		if notifier.target == target {
			notifier.target = nil
		}
	}
}

// Deliver implements followup.Notifier.
func (notifier *FollowupNotifier) Deliver(ctx context.Context, chatID string, threadID *string) {
	notifier.mutex.RLock()
	target := notifier.target
	notifier.mutex.RUnlock()
	if target != nil {
		target.Deliver(ctx, chatID, threadID)
	}
}
