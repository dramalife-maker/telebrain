package brain

import (
	"context"
	"log/slog"
	"strconv"

	domain "telebrain/domain/agent"
	"telebrain/domain/followup"
	"telebrain/domain/relay"
)

// PendingNotices lists the results of finished followups the brain sessions have not been given.
type PendingNotices interface {
	Handle(ctx context.Context) ([]followup.Followup, error)
}

// NoticeMarker records that a result was given to its session.
type NoticeMarker interface {
	Handle(ctx context.Context, id int64) (bool, error)
}

// FollowupNotices connects the brain to the results of finished followups; the zero value gives none.
type FollowupNotices struct {
	Pending PendingNotices
	Marker  NoticeMarker
}

var _ followup.Notifier = (*Brain)(nil)

// Deliver implements followup.Notifier: the session of the conversation gets its pending results now when it is live
// and idle; otherwise they wait for the start of its next turn.
func (brain *Brain) Deliver(ctx context.Context, chatID string, threadID *string) {
	active := brain.getSlot(chatID, threadID)
	if active == nil || !active.turn.TryLock() {
		return
	}
	defer active.turn.Unlock()
	if brain.getSlot(chatID, threadID) != active {
		return
	}
	brain.drainFollowups(ctx, active, chatID, threadID)
}

// drainFollowups gives the session each pending result of its conversation as a silent turn and records it; the
// caller must hold the turn lock of active. A result whose turn failed stays pending.
func (brain *Brain) drainFollowups(ctx context.Context, active *slot, chatID string, threadID *string) {
	notices := brain.options.Followups
	if notices.Pending == nil || notices.Marker == nil {
		return
	}
	pending, err := notices.Pending.Handle(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the pending followup results", "error", err)
		return
	}
	for _, row := range pending {
		if row.ResultSummary == nil || !sameConversation(row, chatID, threadID) {
			continue
		}
		if _, err := brain.silentTurn(domain.WithRunKind(ctx, domain.RunFollowupResult), active, chatID, threadID, followup.ResultPrompt(*row.ResultSummary)); err != nil {
			slog.WarnContext(ctx, "could not give a followup result to the session", "id", row.ID, "chat_id", chatID, "error", err)
			continue
		}
		if _, err := notices.Marker.Handle(ctx, row.ID); err != nil {
			slog.WarnContext(ctx, "could not record a followup result as given", "id", row.ID, "error", err)
		}
	}
}

// sameConversation reports whether a followup reports to the conversation.
func sameConversation(row followup.Followup, chatID string, threadID *string) bool {
	if strconv.FormatInt(row.ChatID, 10) != chatID {
		return false
	}
	var rowThread *string
	if row.ThreadID != nil {
		text := strconv.FormatInt(*row.ThreadID, 10)
		rowThread = &text
	}
	left, right := relay.NormalizeThreadID(rowThread), relay.NormalizeThreadID(threadID)
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
