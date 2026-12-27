package brain

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"telebrain/domain/chat"
	"telebrain/domain/entityref"
	"telebrain/domain/homemessage"
	"telebrain/domain/studio"
)

// HomeMessages keeps the owner's messages of the main conversation; *repository.HomeMessageRepository implements it.
type HomeMessages interface {
	Record(ctx context.Context, message homemessage.Message) (homemessage.Message, error)
}

// homeMessageNote is added to the briefing of the main conversation when the owner's messages get ids.
const homeMessageNote = "擁有者在主場自己寫的訊息，前綴會帶 msg=H-<編號>，那是擁有者自己的話；轉寄的、別人的訊息和指令沒有編號。" +
	"要把事情交給工作室、或照他說的停掉工作室任務時，用 studio_send、studio_stop 的 owner_message_ids 附上這個編號，telebrain 會照原文抄給工作室。"

// recordHome stores a message the owner wrote in the main conversation and returns its id; 0 for a message that gets
// none: another sender's, a forwarded one, one outside the main conversation, or one with no text and no attachment.
func (brain *Brain) recordHome(ctx context.Context, message chat.IncomingMessage) int64 {
	if brain.options.HomeMessages == nil || brain.options.AdminID == "" || message.SenderID != brain.options.AdminID || message.Forwarded ||
		!brain.isHomeConversation(message.ConversationID, message.ThreadID) {
		return 0
	}
	sentAt := message.SentAt
	if sentAt.IsZero() {
		sentAt = brain.options.Now()
	}
	stored, err := brain.options.HomeMessages.Record(ctx, homemessage.Message{
		ChatID: message.ConversationID, ThreadID: message.ThreadID, PlatformMessageID: message.MessageID, Body: message.Text,
		Attachments: attachmentsOf(message), SentAt: sentAt, CreatedAt: brain.options.Now(),
	})
	if err != nil {
		slog.WarnContext(ctx, "could not keep the owner's message of the main conversation", "chat_id", message.ConversationID, "error", err)
		return 0
	}
	return stored.ID
}

// attachmentsOf names the attachments of a message and of the rest of its album.
func attachmentsOf(message chat.IncomingMessage) []homemessage.Attachment {
	var attachments []homemessage.Attachment
	for _, part := range append([]chat.IncomingMessage{message}, message.Album...) {
		if part.Attachment == nil {
			continue
		}
		name := part.Attachment.OriginalName
		if name == "" {
			name = part.Attachment.FileName
		}
		attachments = append(attachments, homemessage.Attachment{Name: name, Photo: part.Attachment.IsPhoto})
	}
	return attachments
}

// HomeTag is the origin line of a message: Tag, with the id of an owner message of the main conversation when it has one.
func HomeTag(message chat.IncomingMessage, homeID int64) string {
	if homeID == 0 {
		return Tag(message)
	}
	thread := ""
	if message.ThreadID != nil {
		thread = *message.ThreadID
	}
	return fmt.Sprintf("[chat_id=%s thread=%s msg=%s]\n", message.ConversationID, thread, entityref.Format(entityref.HomeMessage, homeID))
}

// ownerTurn is the running turn of the main conversation that an owner message with an id started: the id, how many
// handovers the turn made and how many studio tasks it stopped. number tells one turn from the next.
type ownerTurn struct {
	mutex     sync.Mutex
	number    int64
	homeID    int64
	handovers int
	stops     int
}

// promptOwned prompts the session, marking the turn as the owner's while it runs when homeID is not 0.
func (brain *Brain) promptOwned(ctx context.Context, active *slot, text string, images []string, homeID int64) error {
	if homeID != 0 {
		brain.owner.mutex.Lock()
		brain.owner.number++
		brain.owner.homeID, brain.owner.handovers, brain.owner.stops = homeID, 0, 0
		brain.owner.mutex.Unlock()
		defer func() {
			brain.owner.mutex.Lock()
			if brain.owner.homeID == homeID {
				brain.owner.homeID, brain.owner.handovers, brain.owner.stops = 0, 0, 0
			}
			brain.owner.mutex.Unlock()
		}()
	}
	return promptSession(ctx, active.session, text, images)
}

// OwnerTurn is the id of the owner message that started the running turn of the main conversation; 0 when none runs.
func (brain *Brain) OwnerTurn() int64 {
	brain.owner.mutex.Lock()
	defer brain.owner.mutex.Unlock()
	return brain.owner.homeID
}

// ClaimHandover counts one handover of the running owner turn citing the owner messages cited: studio.ErrNoOwnerTurn
// when no owner turn runs, studio.ErrHandoverNotThisTurn when cited lacks the message that started the turn, and
// studio.ErrHandoverTurnLimit when the turn made studio.MaxHandoversPerTurn already.
func (brain *Brain) ClaimHandover(cited []int64) error {
	brain.owner.mutex.Lock()
	defer brain.owner.mutex.Unlock()
	switch {
	case brain.owner.homeID == 0:
		return studio.ErrNoOwnerTurn
	case !slices.Contains(cited, brain.owner.homeID):
		return fmt.Errorf("%w：這個回合是 %s", studio.ErrHandoverNotThisTurn, entityref.Format(entityref.HomeMessage, brain.owner.homeID))
	case brain.owner.handovers >= studio.MaxHandoversPerTurn:
		return studio.ErrHandoverTurnLimit
	}
	brain.owner.handovers++
	return nil
}

// ClaimStop counts one stop of a studio task by the running owner turn citing the owner messages cited, and returns what
// gives it back when nothing was stopped: studio.ErrStopNoOwnerTurn when no owner turn runs, studio.ErrStopNotThisTurn
// when cited lacks the message that started the turn, and studio.ErrStopTurnLimit when the turn stopped
// studio.MaxStopsPerTurn tasks already.
func (brain *Brain) ClaimStop(cited []int64) (giveBack func(), err error) {
	brain.owner.mutex.Lock()
	defer brain.owner.mutex.Unlock()
	switch {
	case brain.owner.homeID == 0:
		return nil, studio.ErrStopNoOwnerTurn
	case !slices.Contains(cited, brain.owner.homeID):
		return nil, fmt.Errorf("%w：這個回合是 %s", studio.ErrStopNotThisTurn, entityref.Format(entityref.HomeMessage, brain.owner.homeID))
	case brain.owner.stops >= studio.MaxStopsPerTurn:
		return nil, studio.ErrStopTurnLimit
	}
	brain.owner.stops++
	turn := brain.owner.number
	return func() {
		brain.owner.mutex.Lock()
		defer brain.owner.mutex.Unlock()
		if brain.owner.number == turn && brain.owner.stops > 0 {
			brain.owner.stops--
		}
	}, nil
}

// isHomeConversation is the main conversation exactly: the chat of the group, in the home topic when there is one.
func (brain *Brain) isHomeConversation(chatID string, threadID *string) bool {
	if brain.options.GroupID == 0 {
		return false
	}
	homeChat, homeThread := brain.mainConversation()
	if chatID != homeChat || (threadID == nil) != (homeThread == nil) {
		return false
	}
	return threadID == nil || *threadID == *homeThread
}
