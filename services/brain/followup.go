package brain

import (
	"context"
	"log/slog"
	"slices"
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

// Deliver implements followup.Notifier. A result of a followup made in an advice discussion goes to that discussion;
// the session of the conversation gets its other pending results now when it is live and idle, otherwise they wait for
// the start of its next turn.
func (brain *Brain) Deliver(ctx context.Context, chatID string, threadID *string) {
	brain.deliverAdviceResults(ctx, chatID, threadID)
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

// pendingResults lists the finished followups whose result no session has been given.
func (brain *Brain) pendingResults(ctx context.Context) []followup.Followup {
	notices := brain.options.Followups
	if notices.Pending == nil || notices.Marker == nil {
		return nil
	}
	pending, err := notices.Pending.Handle(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the pending followup results", "error", err)
		return nil
	}
	return slices.DeleteFunc(pending, func(row followup.Followup) bool { return row.ResultSummary == nil })
}

// markGiven records that a result was given to its session.
func (brain *Brain) markGiven(ctx context.Context, id int64) {
	if _, err := brain.options.Followups.Marker.Handle(ctx, id); err != nil {
		slog.WarnContext(ctx, "could not record a followup result as given", "id", id, "error", err)
	}
}

// drainFollowups gives the session each pending result of its conversation as a silent turn and records it; the
// caller must hold the turn lock of active. A result whose turn failed stays pending. A result of an advice discussion
// is left to that discussion unless the advice is gone.
func (brain *Brain) drainFollowups(ctx context.Context, active *slot, chatID string, threadID *string) {
	for _, row := range brain.pendingResults(ctx) {
		if !sameConversation(row, chatID, threadID) || brain.belongsToDiscussion(ctx, row) {
			continue
		}
		if _, err := brain.silentTurn(domain.WithRunKind(ctx, domain.RunFollowupResult), active, chatID, threadID, followup.ResultPrompt(*row.ResultSummary)); err != nil {
			slog.WarnContext(ctx, "could not give a followup result to the session", "id", row.ID, "chat_id", chatID, "error", err)
			continue
		}
		brain.markGiven(ctx, row.ID)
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
