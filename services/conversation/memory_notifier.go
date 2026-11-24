package conversation

import (
	"context"
	"sync"

	"telebrain/domain/memory"
)

// MemoryNotice receives the memory changes that live sessions are told about; the brain implements it.
type MemoryNotice interface {
	NotifyMemoryAdded(ctx context.Context, content string, scope memory.Scope)
	NotifyMemoryUpdated(ctx context.Context, content string, scope memory.Scope)
}

// MemoryNotifier forwards memory changes to the brain that is running now. The brain lives from one start of the
// conversation service to its stop, so the notifier holds the current one and does nothing while there is none.
// A notice is delivered in the background so the tool or command that caused it is not held up by a busy session.
type MemoryNotifier struct {
	mutex   sync.RWMutex
	target  MemoryNotice
	pending sync.WaitGroup
}

// NewMemoryNotifier creates a notifier with no brain attached.
func NewMemoryNotifier() *MemoryNotifier { return &MemoryNotifier{} }

// Attach makes target the receiver of the notices; the returned function detaches it.
func (notifier *MemoryNotifier) Attach(target MemoryNotice) (detach func()) {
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

// Added tells the attached brain that a memory was added.
func (notifier *MemoryNotifier) Added(ctx context.Context, content string, scope memory.Scope) {
	notifier.dispatch(ctx, func(target MemoryNotice, background context.Context) {
		target.NotifyMemoryAdded(background, content, scope)
	})
}

// Updated tells the attached brain that a memory was updated.
func (notifier *MemoryNotifier) Updated(ctx context.Context, content string, scope memory.Scope) {
	notifier.dispatch(ctx, func(target MemoryNotice, background context.Context) {
		target.NotifyMemoryUpdated(background, content, scope)
	})
}

// Wait returns once every notice sent so far has been delivered.
func (notifier *MemoryNotifier) Wait() { notifier.pending.Wait() }

func (notifier *MemoryNotifier) dispatch(ctx context.Context, deliver func(MemoryNotice, context.Context)) {
	notifier.mutex.RLock()
	target := notifier.target
	notifier.mutex.RUnlock()
	if target == nil {
		return
	}
	background := context.WithoutCancel(ctx)
	notifier.pending.Add(1)
	go func() {
		defer notifier.pending.Done()
		deliver(target, background)
	}()
}
