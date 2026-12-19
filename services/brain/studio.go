package brain

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/studio"
)

// PendingStudioNotices lists the events of the studios the coordinator has not been told of, oldest first.
type PendingStudioNotices interface {
	Pending(ctx context.Context) ([]studio.Notice, error)
}

// StudioNoticeMarker records that the coordinator was told of an event, at the start of the turn that told it.
type StudioNoticeMarker interface {
	Mark(ctx context.Context, eventID int64, at time.Time) (bool, error)
}

// StudioNotices connects the brain to the reports and failures of the studios; the zero value gives none.
type StudioNotices struct {
	Pending PendingStudioNotices
	Marker  StudioNoticeMarker
}

// mainConversation is the conversation the notices of the studios go to: the home topic of the group.
func (brain *Brain) mainConversation() (chatID string, threadID *string) {
	chatID = strconv.FormatInt(brain.options.GroupID, 10)
	if home := brain.options.HomeThreadID; home != nil {
		thread := strconv.FormatInt(*home, 10)
		threadID = &thread
	}
	return chatID, threadID
}

// DeliverStudio gives the pending studio notices to the session of the main conversation as silent turns when it is
// idle now, opening the session when it has none; a session in a turn gets them at the start of its next one.
func (brain *Brain) DeliverStudio(ctx context.Context) {
	if brain.options.Studios.Pending == nil || brain.options.Studios.Marker == nil || brain.options.GroupID == 0 {
		return
	}
	if pending, err := brain.options.Studios.Pending.Pending(ctx); err != nil || len(pending) == 0 {
		return
	}
	chatID, threadID := brain.mainConversation()
	active, err := brain.ensureSlot(ctx, chatID, threadID, false)
	if err != nil {
		slog.WarnContext(ctx, "could not open the main session for a studio notice", "error", err)
		return
	}
	if !active.turn.TryLock() {
		return
	}
	defer active.turn.Unlock()
	if brain.getSlot(chatID, threadID) != active {
		return
	}
	brain.drainStudios(ctx, active, chatID, threadID)
}

// drainStudios gives the session each pending studio notice as a silent turn and records it; the caller must hold the
// turn lock of active. A notice whose turn failed stays pending.
func (brain *Brain) drainStudios(ctx context.Context, active *slot, chatID string, threadID *string) {
	notices := brain.options.Studios
	if notices.Pending == nil || notices.Marker == nil || !brain.isHomeConversation(chatID, threadID) {
		return
	}
	pending, err := notices.Pending.Pending(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the pending studio notices", "error", err)
		return
	}
	for _, notice := range pending {
		turnCtx := domain.WithStudioRef(domain.WithRunKind(ctx, domain.RunStudioResult), domain.StudioRef{ID: notice.Event.StudioID, Name: notice.StudioName})
		given := time.Now()
		if _, err := brain.silentTurn(turnCtx, active, chatID, threadID, studio.NoticePrompt(notice)); err != nil {
			slog.WarnContext(ctx, "could not give a studio notice to the session", "event", notice.Event.ID, "error", err)
			continue
		}
		if _, err := notices.Marker.Mark(ctx, notice.Event.ID, given); err != nil {
			slog.WarnContext(ctx, "could not record a studio notice as given", "event", notice.Event.ID, "error", err)
		}
	}
}
