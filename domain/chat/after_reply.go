package chat

import (
	"context"
	"sync"
)

type afterReplyKey struct{}

// afterReply holds the work that must wait until the reply to a command has been sent.
type afterReply struct {
	mutex      sync.Mutex
	work       []func()
	isReleased bool
}

// WithAfterReply returns a context whose AfterReply work is held until release is called; release runs the held work
// in the order it was registered, once.
func WithAfterReply(ctx context.Context) (context.Context, func()) {
	held := &afterReply{}
	return context.WithValue(ctx, afterReplyKey{}, held), held.release
}

func (held *afterReply) release() {
	held.mutex.Lock()
	if held.isReleased {
		held.mutex.Unlock()
		return
	}
	held.isReleased = true
	work := held.work
	held.work = nil
	held.mutex.Unlock()
	for _, run := range work {
		run()
	}
}

// AfterReply runs work once the reply to the command of ctx has been sent. Without a WithAfterReply context, or
// after its release, work runs at once.
func AfterReply(ctx context.Context, work func()) {
	held, isHeld := ctx.Value(afterReplyKey{}).(*afterReply)
	if !isHeld {
		work()
		return
	}
	held.mutex.Lock()
	if held.isReleased {
		held.mutex.Unlock()
		work()
		return
	}
	held.work = append(held.work, work)
	held.mutex.Unlock()
}
