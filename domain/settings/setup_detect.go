package settings

import (
	"context"
	"errors"
	"regexp"
	"time"
)

var botTokenShape = regexp.MustCompile(`^\d{6,}:[A-Za-z0-9_-]{20,}$`)

// Failures of the chat detection of the first-run setup.
var (
	// ErrDetectWhileRunning refuses detection while the runtime is polling the bot.
	ErrDetectWhileRunning = errors.New("chat detection is unavailable while the runtime is running")
	// ErrBotTokenFormat is a token that is not shaped like a bot token.
	ErrBotTokenFormat = errors.New("bot token format is invalid")
	// ErrBotTokenRejected is a token Telegram does not accept.
	ErrBotTokenRejected = errors.New("telegram rejected the bot token")
	// ErrBotWebhookActive is a bot with a webhook, whose updates cannot be polled.
	ErrBotWebhookActive = errors.New("the bot has a webhook")
	// ErrTelegramUnreachable is a Telegram request that timed out, did not connect or failed for another reason.
	ErrTelegramUnreachable = errors.New("telegram is unreachable")
)

// ValidBotToken reports whether token is shaped like a bot token; it does not ask Telegram.
func ValidBotToken(token string) bool {
	return botTokenShape.MatchString(token)
}

// SeenChatKind is the kind of a chat the detection reports.
type SeenChatKind string

// Kinds of detected chats; channels are never reported.
const (
	SeenChatPrivate    SeenChatKind = "private"
	SeenChatGroup      SeenChatKind = "group"
	SeenChatSupergroup SeenChatKind = "supergroup"
)

// SeenChat is a chat that sent the bot a message it has not acknowledged yet.
type SeenChat struct {
	ChatID int64
	Kind   SeenChatKind
	// Title is the group title, or the name of the person in a private chat; the chat id when neither is known.
	Title string
	// FromID is the latest sender that is a person; nil when only bots, anonymous administrators or channels sent.
	FromID *int64
	// FromName is the name of FromID, empty when FromID is nil.
	FromName string
	// LastAt is the time of the latest message of the chat.
	LastAt time.Time
}

// ChatDetection is what the bot of a token has seen.
type ChatDetection struct {
	BotUsername string
	// Chats are unique by ChatID, newest first.
	Chats []SeenChat
}

// ChatDetector reads the pending updates of a bot without acknowledging them.
type ChatDetector interface {
	// DetectChats fails with ErrBotTokenRejected, ErrBotWebhookActive or ErrTelegramUnreachable (wrapped); the error
	// text never carries the token.
	DetectChats(ctx context.Context, token string) (ChatDetection, error)
}
