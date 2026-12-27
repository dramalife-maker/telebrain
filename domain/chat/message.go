// Package chat holds the chat-platform neutral message model.
package chat

import (
	"time"

	"telebrain/domain/hometopic"
)

// IncomingMessage is a message an allowed sender wrote to the bot.
// ConversationID is the platform chat id; a nil ThreadID is the main conversation of the chat.
type IncomingMessage struct {
	ConversationID string
	MessageID      string
	SenderID       string
	Text           string
	// SenderTextLength is the length in characters of what the sender wrote, before the platform adapter put a label or
	// block around it, as it does for a forwarded message; 0 means the length of Text.
	SenderTextLength int
	ThreadID         *string
	// HomeTopic is where the message was written when it belongs to the main conversation of a split home chat, whose key
	// ThreadID then is; blank otherwise.
	HomeTopic        hometopic.Kind
	ReplyToMessageID *string
	// Mentioned reports whether the message mentions the bot by username.
	Mentioned bool
	// Forwarded reports whether the message was forwarded from another chat or person; its text is then theirs.
	Forwarded bool
	// IsGroup reports whether the chat is anything but a private chat.
	IsGroup bool
	// SentAt is when the platform says the message was sent; zero when it did not say.
	SentAt time.Time
	// Attachment is the document or photo the message carries; Text is then its caption.
	Attachment *Attachment
	// Album holds the other messages of the same album in arrival order, each with its own MessageID and Attachment;
	// their texts are already part of Text.
	Album []IncomingMessage
}

// Attachment is a document or photo a user uploaded; it is downloaded later with FileID.
type Attachment struct {
	// FileName is the name the sender's device gave the file, or the platform's unique file id when it gave none.
	FileName string
	// FileID is the platform id the file is downloaded with.
	FileID string
	// OriginalName is the name the sender gave the file, empty when there was none (FileName is then an id).
	OriginalName string
	// Size is the size of the file in bytes, 0 when the platform did not say.
	Size int64
	// IsPhoto is true for a photo; false is a document.
	IsPhoto bool
}
