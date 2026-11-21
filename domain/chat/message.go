// Package chat holds the chat-platform neutral message model.
package chat

// IncomingMessage is a message an allowed sender wrote to the bot.
// ConversationID is the platform chat id; a nil ThreadID is the main conversation of the chat.
type IncomingMessage struct {
	ConversationID   string
	MessageID        string
	SenderID         string
	Text             string
	ThreadID         *string
	ReplyToMessageID *string
	// Mentioned reports whether the message mentions the bot by username.
	Mentioned bool
	// IsGroup reports whether the chat is anything but a private chat.
	IsGroup bool
}
