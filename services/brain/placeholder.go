package brain

import (
	"context"
	"log/slog"
	"sync"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
)

// Placeholder texts and the silence that escalates them.
const (
	labelInitial      = "…"
	labelThinking     = "思考中…"
	labelTooling      = "執行工具中…"
	labelStillWorking = "仍在處理…"
	labelMaybeStuck   = "可能卡住，若太久可再傳一則或稍後重試"

	idleHint        = 15 * time.Second
	stuckHint       = 300 * time.Second
	editMinInterval = 2 * time.Second
	statusTick      = time.Second
)

type phase int

const (
	phaseInitial phase = iota
	phaseThinking
	phaseTooling
	phaseStillWorking
	phaseMaybeStuck
)

func (current phase) label() string {
	switch current {
	case phaseThinking:
		return labelThinking
	case phaseTooling:
		return labelTooling
	case phaseStillWorking:
		return labelStillWorking
	case phaseMaybeStuck:
		return labelMaybeStuck
	default:
		return labelInitial
	}
}

// placeholderStatus decides what text the placeholder message shows; it never edits by itself.
type placeholderStatus struct {
	phase        phase
	lastActivity time.Time
	lastEditAt   *time.Time
	lastSent     string
	pending      *string
}

func newPlaceholderStatus(now time.Time) *placeholderStatus {
	return &placeholderStatus{phase: phaseInitial, lastActivity: now, lastSent: labelInitial}
}

// tryEmit returns desired when it differs from the last text and the edit interval allows it; otherwise it is kept as pending.
func (status *placeholderStatus) tryEmit(desired string, now time.Time) *string {
	if desired == status.lastSent {
		status.pending = nil
		return nil
	}
	if status.lastEditAt != nil && now.Sub(*status.lastEditAt) < editMinInterval {
		status.pending = &desired
		return nil
	}
	status.lastEditAt = &now
	status.lastSent = desired
	status.pending = nil
	return &desired
}

func (status *placeholderStatus) flushPending(now time.Time) *string {
	if status.pending == nil {
		return nil
	}
	return status.tryEmit(*status.pending, now)
}

func (status *placeholderStatus) emitPhase(now time.Time) *string {
	if edit := status.tryEmit(status.phase.label(), now); edit != nil {
		return edit
	}
	return status.flushPending(now)
}

// onEvent returns the text to edit in after an agent update, or nil.
func (status *placeholderStatus) onEvent(event domain.Event, now time.Time) *string {
	switch event.Kind {
	case domain.EventThought:
		status.phase, status.lastActivity = phaseThinking, now
		return status.emitPhase(now)
	case domain.EventTool:
		status.phase, status.lastActivity = phaseTooling, now
		return status.emitPhase(now)
	default:
		if event.Text != "" {
			status.lastActivity = now
		}
		return status.flushPending(now)
	}
}

// onTick returns the text to edit in after a quiet moment, or nil.
func (status *placeholderStatus) onTick(now time.Time) *string {
	idle := now.Sub(status.lastActivity)
	switch {
	case idle >= stuckHint:
		if status.phase != phaseMaybeStuck {
			status.phase = phaseMaybeStuck
			return status.emitPhase(now)
		}
	case idle >= idleHint && status.phase != phaseStillWorking && status.phase != phaseMaybeStuck:
		status.phase = phaseStillWorking
		return status.emitPhase(now)
	}
	return status.flushPending(now)
}

// liveStatus keeps a placeholder message up to date while a turn runs.
type liveStatus struct {
	messenger chat.Messenger
	chatID    string
	messageID string

	mutex     sync.Mutex
	status    *placeholderStatus
	isStopped bool
	stop      context.CancelFunc
}

// startLiveStatus edits the placeholder as events arrive and as the turn stays quiet, until stop.
func startLiveStatus(ctx context.Context, messenger chat.Messenger, chatID, messageID string) *liveStatus {
	watchCtx, cancel := context.WithCancel(ctx)
	live := &liveStatus{messenger: messenger, chatID: chatID, messageID: messageID, status: newPlaceholderStatus(time.Now()), stop: cancel}
	go live.watchIdle(watchCtx)
	return live
}

func (live *liveStatus) watchIdle(ctx context.Context) {
	ticker := time.NewTicker(statusTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			live.mutex.Lock()
			edit := live.status.onTick(now)
			live.mutex.Unlock()
			live.apply(ctx, edit)
		}
	}
}

// onEvent feeds an agent update to the status.
func (live *liveStatus) onEvent(ctx context.Context, event domain.Event) {
	live.mutex.Lock()
	edit := live.status.onEvent(event, time.Now())
	live.mutex.Unlock()
	live.apply(ctx, edit)
}

func (live *liveStatus) apply(ctx context.Context, edit *string) {
	live.mutex.Lock()
	isStopped := live.isStopped
	live.mutex.Unlock()
	if edit == nil || isStopped {
		return
	}
	if err := live.messenger.Edit(ctx, live.chatID, live.messageID, *edit, chat.FormatPlain); err != nil {
		slog.WarnContext(ctx, "live status edit failed", "error", err)
	}
}

// close ends the watcher; later events do not edit the message.
func (live *liveStatus) close() {
	live.mutex.Lock()
	live.isStopped = true
	live.mutex.Unlock()
	live.stop()
}
