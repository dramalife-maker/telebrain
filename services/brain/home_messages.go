package brain

import (
	"context"
	"fmt"
	"log/slog"

	"telebrain/domain/chat"
	"telebrain/domain/entityref"
	"telebrain/domain/homemessage"
)

// HomeMessages keeps the owner's messages of the main conversation; *repository.HomeMessageRepository implements it.
type HomeMessages interface {
	Record(ctx context.Context, message homemessage.Message) (homemessage.Message, error)
}

// homeMessageNote is added to the briefing of the main conversation when the owner's messages get ids.
const homeMessageNote = "擁有者在主場自己寫的訊息，前綴會帶 msg=H-<編號>，那是擁有者自己的話；轉寄的、別人的訊息和指令沒有編號。" +
	"要把事情交給工作室時，用 studio_send 的 owner_message_ids 附上這個編號，telebrain 會照原文抄給工作室。"

// recordHome stores a message the owner wrote in the main conversation and returns its id; 0 for a message that gets
// none: another sender's, a forwarded one, one outside the main conversation, or one with no text and no attachment.
func (brain *Brain) recordHome(ctx context.Context, message chat.IncomingMessage) int64 {
	if brain.options.HomeMessages == nil || brain.options.AdminID == "" || message.SenderID != brain.options.AdminID || message.Forwarded ||
		!brain.isMainChat(message.ConversationID, message.ThreadID) {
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

// OwnerTurn tells whether the main conversation is running a turn that a message of the owner with an id started.
func (brain *Brain) OwnerTurn() bool { return brain.ownerTurns.Load() > 0 }
