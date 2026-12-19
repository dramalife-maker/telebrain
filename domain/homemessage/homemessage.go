// Package homemessage holds the messages the owner writes in the main conversation, kept so the coordinator can cite
// them by id (H-<n>) and telebrain can copy them word for word.
package homemessage

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits and keeping of the messages.
const (
	// MaxBodyChars is the longest text kept: the longest Telegram message.
	MaxBodyChars = 4096
	// MaxTextChars is the longest Text: the longest owner message a studio conversation takes as a copy.
	MaxTextChars = 4096
	// RetentionDays is how long a message is kept after it was sent.
	RetentionDays = 7
	// MaxAttachments is how many attachments of one message are named.
	MaxAttachments = 10
	// MaxAttachmentNameChars is the longest attachment name kept.
	MaxAttachmentNameChars = 100
)

// ErrNotFound is an id no message has.
var ErrNotFound = errors.New("找不到這則主場訊息")

// Attachment is a file the message carried, named only; the file is not kept here.
type Attachment struct {
	Name  string `json:"name"`
	Photo bool   `json:"photo"`
}

// Message is one row of home_messages. ThreadID is nil for the general conversation of the chat; PlatformMessageID is
// the id the chat platform gave it (the first message of an album). SentAt is when the platform says it was sent.
type Message struct {
	ID                int64
	ChatID            string
	ThreadID          *string
	PlatformMessageID string
	Body              string
	Attachments       []Attachment
	SentAt            time.Time
	CreatedAt         time.Time
}

// Clean returns the message with its body cut to MaxBodyChars characters and at most MaxAttachments attachments whose
// names are cut to MaxAttachmentNameChars; ok is false for a message with no text and no attachment, or with no chat or
// platform id.
func (message Message) Clean() (Message, bool) {
	message.Body = cut(strings.TrimSpace(message.Body), MaxBodyChars)
	if len(message.Attachments) > MaxAttachments {
		message.Attachments = message.Attachments[:MaxAttachments]
	}
	attachments := make([]Attachment, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		attachment.Name = cut(attachment.Name, MaxAttachmentNameChars)
		attachments = append(attachments, attachment)
	}
	message.Attachments = attachments
	if message.Attachments == nil {
		message.Attachments = []Attachment{}
	}
	ok := message.ChatID != "" && message.PlatformMessageID != "" && (utf8.RuneCountInString(message.Body) > 0 || len(message.Attachments) > 0)
	return message, ok
}

// Text is the body as it is copied: the text, then one line per attachment, which the copy names but cannot carry; at
// most MaxTextChars characters, the text cut and ending in … when the attachment lines leave it less room.
func (message Message) Text() string {
	names := make([]string, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		kind := "檔案"
		if attachment.Photo {
			kind = "圖片"
		}
		names = append(names, "（附件："+kind+" "+cut(attachment.Name, MaxAttachmentNameChars)+"，工作室看不到）")
	}
	tail := strings.Join(names, "\n")
	if message.Body == "" {
		return cut(tail, MaxTextChars)
	}
	if tail == "" {
		return cut(message.Body, MaxTextChars)
	}
	room := MaxTextChars - utf8.RuneCountInString(tail) - 1
	return cut(message.Body, max(room, 1)) + "\n" + tail
}

// cut is text cut to limit characters, ending in … when it was longer.
func cut(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// Repository stores the messages.
type Repository interface {
	// Record stores a cleaned message and returns it with its id; the same chat and platform message id returns the
	// stored one.
	Record(ctx context.Context, message Message) (Message, error)
	// Messages are the messages among ids, in the order of ids; ids nothing has are left out.
	Messages(ctx context.Context, ids []int64) ([]Message, error)
	// Prune deletes the messages sent before before and returns how many.
	Prune(ctx context.Context, before time.Time) (int64, error)
}
