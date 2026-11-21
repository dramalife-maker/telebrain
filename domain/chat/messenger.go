package chat

import "context"

// SendRequest is a new message; ThreadID nil is the main conversation of the chat.
type SendRequest struct {
	ChatID           string
	ThreadID         *string
	ReplyToMessageID *string
	Text             string
	Format           Format
}

// Messenger writes messages to a chat platform.
type Messenger interface {
	// MaxMessageLength is the longest text the platform accepts in one message.
	MaxMessageLength() int
	// Send posts a new message and returns its id.
	Send(ctx context.Context, request SendRequest) (string, error)
	// Edit replaces the text of a plain or html message; an unchanged text is not an error.
	Edit(ctx context.Context, chatID, messageID, text string, format Format) error
	// Delete removes a message.
	Delete(ctx context.Context, chatID, messageID string) error
}

// SendFileRequest is a local file sent to a chat as a document; Caption may be empty.
type SendFileRequest struct {
	ChatID   string
	ThreadID *string
	Path     string
	Caption  string
}

// FileSender sends local files to a chat platform.
type FileSender interface {
	// SendFile uploads the file and returns the id of the message that carries it.
	SendFile(ctx context.Context, request SendFileRequest) (string, error)
}

// TopicManager opens and ends the topics (forum threads) of a chat.
type TopicManager interface {
	// OpenThread creates a topic named title (at most 128 characters) and returns its thread id.
	OpenThread(ctx context.Context, chatID, title string) (string, error)
	// CloseThread ends a topic: a private chat deletes it, a forum supergroup closes it.
	CloseThread(ctx context.Context, chatID, threadID string) error
}
