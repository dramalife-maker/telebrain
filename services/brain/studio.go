package brain

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	"telebrain/domain/relay"
	"telebrain/domain/studio"
)

// PendingStudioNotices lists the events of the studios the coordinator has not been told of, oldest first.
type PendingStudioNotices interface {
	Pending(ctx context.Context) ([]studio.Notice, error)
}

// StudioNoticeMarker records that the owner was told of an event, once the message of its notice was sent.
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

// unsentNotice is the message of a studio notice the coordinator answered. It is kept until the message is sent and the
// notice recorded, so a notice is never given to the coordinator twice; sent is true once only the record is missing,
// and then sentAt is the time the message was sent, which is the time to record.
type unsentNotice struct {
	text   string
	sent   bool
	sentAt time.Time
}

func (brain *Brain) unsent(eventID int64) (*unsentNotice, bool) {
	brain.studioUnsentMutex.Lock()
	defer brain.studioUnsentMutex.Unlock()
	kept, found := brain.studioUnsent[eventID]
	return kept, found
}

func (brain *Brain) keepUnsent(eventID int64, kept *unsentNotice) {
	brain.studioUnsentMutex.Lock()
	defer brain.studioUnsentMutex.Unlock()
	if brain.studioUnsent == nil {
		brain.studioUnsent = map[int64]*unsentNotice{}
	}
	brain.studioUnsent[eventID] = kept
}

func (brain *Brain) forgetUnsent(eventID int64) {
	brain.studioUnsentMutex.Lock()
	defer brain.studioUnsentMutex.Unlock()
	delete(brain.studioUnsent, eventID)
}

// noticeMessage is what the owner gets of a notice: the reply the coordinator queued with send_message for the
// conversation, else its streamed text, else the fixed line; false when nothing is to be sent. Files are not sent. A
// handover notice that is quiet sends nothing, or only what the coordinator wrote when the PM also said something; the
// answer NothingToTell counts as writing nothing.
func noticeMessage(notice studio.Notice, streamed string, reply relay.Reply, queued bool) (string, chat.Format, bool) {
	quiet := studio.QuietOf(notice)
	if quiet == studio.QuietAlways {
		return "", chat.FormatPlain, false
	}
	said, format := strings.TrimSpace(reply.Text), chat.FormatFromLabel(reply.Format)
	if !queued || said == "" {
		said, format = streamed, chat.DetectFormat(streamed)
	}
	if said == studio.NothingToTell {
		said = ""
	}
	switch {
	case said != "":
		return said, format, true
	case quiet == studio.QuietUnlessAsked:
		return "", chat.FormatPlain, false
	}
	return studio.NoticeFallback(notice), chat.FormatPlain, true
}

// sendNotice sends the message of a notice to the conversation as a message of its own.
func (brain *Brain) sendNotice(ctx context.Context, chatID string, threadID *string, text string, format chat.Format) bool {
	messenger := brain.options.Messenger
	if format != chat.FormatRichMessage {
		text = Fit(text, messenger.MaxMessageLength())
	}
	if _, err := messenger.Send(hometopic.To(ctx, hometopic.Studio), chat.SendRequest{ChatID: chatID, ThreadID: threadID, Text: text, Format: format}); err != nil {
		slog.WarnContext(ctx, "could not send a studio notice to the main conversation", "error", err)
		return false
	}
	return true
}

// drainStudios gives the session each pending studio notice as a silent turn and sends what the coordinator said to the
// conversation as a message of its own; the notice is recorded once that message was sent. The caller must hold the turn
// lock of active. A notice whose turn failed stays pending. A message that could not be sent is kept and sent again as
// plain text, without another turn, and the notices after it wait.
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
		kept, isKept := brain.unsent(notice.Event.ID)
		if !isKept {
			turnCtx := domain.WithStudioRef(domain.WithRunKind(ctx, domain.RunStudioResult), domain.StudioRef{ID: notice.Event.StudioID, Name: notice.StudioName})
			streamed, reply, queued, err := brain.quietTurn(turnCtx, active, chatID, threadID, studio.NoticePrompt(notice))
			if err != nil {
				slog.WarnContext(ctx, "could not give a studio notice to the session", "event", notice.Event.ID, "error", err)
				continue
			}
			text, format, tell := noticeMessage(notice, streamed, reply, queued)
			switch {
			case !tell:
				kept = &unsentNotice{sent: true, sentAt: brain.options.Now()}
			case !brain.sendNotice(ctx, chatID, threadID, text, format):
				brain.keepUnsent(notice.Event.ID, &unsentNotice{text: text})
				return
			default:
				kept = &unsentNotice{text: text, sent: true, sentAt: brain.options.Now()}
			}
		} else if !kept.sent {
			if !brain.sendNotice(ctx, chatID, threadID, kept.text, chat.FormatPlain) {
				return
			}
			kept.sent, kept.sentAt = true, brain.options.Now()
		}
		if _, err := notices.Marker.Mark(ctx, notice.Event.ID, kept.sentAt); err != nil {
			slog.WarnContext(ctx, "could not record a studio notice as delivered", "event", notice.Event.ID, "error", err)
			brain.keepUnsent(notice.Event.ID, kept)
			return
		}
		brain.forgetUnsent(notice.Event.ID)
	}
}
