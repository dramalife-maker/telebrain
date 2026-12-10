package brain

import (
	"context"
	"log/slog"
	"sync"

	domain "telebrain/domain/agent"
	"telebrain/domain/memory"
)

const (
	memoryAddedNotice   = "新增長期記憶："
	memoryUpdatedNotice = "更新長期記憶："
)

// NotifyMemoryAdded silently prompts the live main-chat sessions the new memory applies to.
func (brain *Brain) NotifyMemoryAdded(ctx context.Context, content string, scope memory.Scope) {
	brain.notifyMemory(ctx, memoryAddedNotice+content, scope)
}

// NotifyMemoryUpdated silently prompts the live main-chat sessions the updated memory applies to.
func (brain *Brain) NotifyMemoryUpdated(ctx context.Context, content string, scope memory.Scope) {
	brain.notifyMemory(ctx, memoryUpdatedNotice+content, scope)
}

// notifyMemory prompts every live main-chat session with text: all of them for a global memory, only the one with
// the same chat and thread for a scoped memory. Topic sessions are never notified. Each session is prompted under its
// turn lock, so a running turn finishes first and the notice turn is silent; the call returns when every session
// has been prompted, so a caller that must not wait runs it in the background.
func (brain *Brain) notifyMemory(ctx context.Context, text string, scope memory.Scope) {
	scope = scope.Normalize()
	var prompting sync.WaitGroup
	for _, target := range brain.liveSlots() {
		if !brain.isMainChat(target.chatID, target.threadID) {
			continue
		}
		if !scope.IsGlobal() && !scope.Equal(memory.Scope{ChatID: &target.chatID, ThreadID: target.threadID}) {
			continue
		}
		prompting.Add(1)
		go func() {
			defer prompting.Done()
			brain.notifySession(ctx, target, text)
		}()
	}
	prompting.Wait()
}

// notifySession gives one session the notice once its running turn is over; a session that was replaced while
// waiting is left alone.
func (brain *Brain) notifySession(ctx context.Context, target liveSlot, text string) {
	target.active.turn.Lock()
	defer target.active.turn.Unlock()
	if brain.getSlot(target.chatID, target.threadID) != target.active {
		return
	}
	if _, err := brain.silentTurn(domain.WithRunKind(ctx, domain.RunMemoryNotice), target.active, target.chatID, target.threadID, text); err != nil {
		slog.WarnContext(ctx, "could not notify the session of a memory change", "chat_id", target.chatID, "error", err)
	}
}

type liveSlot struct {
	chatID   string
	threadID *string
	active   *slot
}

// liveSlots is a snapshot of the live sessions with their conversation.
func (brain *Brain) liveSlots() []liveSlot {
	brain.slotsMutex.Lock()
	defer brain.slotsMutex.Unlock()
	live := make([]liveSlot, 0, len(brain.slots))
	for key, active := range brain.slots {
		target := liveSlot{chatID: key.chatID, active: active}
		if key.hasThread {
			thread := key.threadID
			target.threadID = &thread
		}
		live = append(live, target)
	}
	return live
}
