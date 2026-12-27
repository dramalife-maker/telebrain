package telegram

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"

	"telebrain/domain/hometopic"
)

const (
	// captionLimit is the longest caption of a file.
	captionLimit = 1024
	// unjoinable is the limit of a content no line can be put into.
	unjoinable = 0
	// maxFallenMessages is how many messages that carry a fallback line are remembered for their edits.
	maxFallenMessages = 200
)

// Destination is where one attempt to send a message goes.
type Destination struct {
	// ThreadID is the topic; nil is the chat without a topic.
	ThreadID *int64
	// FirstLine, when not empty, is put before the content of the message.
	FirstLine string
	// Placed is true when the topic was chosen for the message, so the message it replies to may be in another one.
	Placed bool
}

// HomeRouter chooses the topic of the messages sent to the home chat.
type HomeRouter interface {
	// Route calls send with the topic of a message that its caller sends to a chat and topic, and again with another one
	// when that topic cannot be written; the result is that of the last call.
	Route(ctx context.Context, chatID int64, threadID *int64, send func(Destination) (int64, error)) (int64, error)
	// Written is where a message was written in the home chat: its home topic, or Main without a topic; false for another
	// chat and for a topic of the owner's own.
	Written(chatID int64, threadID *string) (hometopic.Kind, bool)
	// HomeThread is the topic of the key of the main conversation; nil is none.
	HomeThread() *string
}

// UseHomeRouter lets router choose the topic of every message this client sends to the home chat; call it before the
// client is shared.
func (client *Client) UseHomeRouter(router HomeRouter) { client.home = router }

// HomeRouter is the router of the client, nil while the home chat is not split into topics.
func (client *Client) HomeRouter() HomeRouter { return client.home }

// place sends one message with the topic its router chooses. limit is the longest content the message can hold;
// a first line that does not fit, or cannot be put into the content (unjoinable), is sent as a message of its own.
func (client *Client) place(ctx context.Context, chatID int64, threadID *int64, content string, limit int, send func(to Destination, content string) (int64, error)) (int64, error) {
	if client.home == nil {
		return send(Destination{ThreadID: threadID}, content)
	}
	return client.home.Route(ctx, chatID, threadID, func(to Destination) (int64, error) {
		if to.FirstLine == "" {
			return send(to, content)
		}
		joined, fits := joinLine(to.FirstLine, content, limit)
		if !fits {
			if _, err := client.SendSilently(ctx, chatID, to.ThreadID, to.FirstLine); err != nil {
				return 0, err
			}
			return send(to, content)
		}
		sent, err := send(to, joined)
		if err == nil && sent != 0 {
			client.fallen.keep(sent, to.FirstLine)
		}
		return sent, err
	})
}

// joinLine is line above content when both fit in limit.
func joinLine(line, content string, limit int) (string, bool) {
	if content == "" && limit != unjoinable {
		return line, true
	}
	joined := line + "\n" + content
	if len(utf16.Encode([]rune(joined))) > limit {
		return content, false
	}
	return joined, true
}

// editedText is the new text of a message, below the line it was sent with when it carries one and both fit.
func (client *Client) editedText(messageID int64, text string) string {
	if line, carries := client.fallen.line(messageID); carries {
		text, _ = joinLine(line, text, messageLimit)
	}
	return text
}

// SendSilently sends text without a sound to a topic exactly as given, and returns the message id.
func (client *Client) SendSilently(ctx context.Context, chatID int64, threadID *int64, text string) (int64, error) {
	var sent sentMessage
	payload := sendMessageRequest{ChatID: chatID, Text: text, ThreadID: threadID, Silent: true}
	if err := client.call(ctx, "sendMessage", payload, &sent); err != nil {
		return 0, err
	}
	return sent.MessageID, nil
}

// SendQuietly sends text without a sound; like every other message to the home chat, it goes to the topic the router
// chooses.
func (client *Client) SendQuietly(ctx context.Context, chatID int64, threadID *int64, text string) (int64, error) {
	return client.place(ctx, chatID, threadID, text, messageLimit, func(to Destination, content string) (int64, error) {
		return client.SendSilently(ctx, chatID, to.ThreadID, content)
	})
}

// CreateTopic makes a topic in a chat and returns its thread id.
func (client *Client) CreateTopic(ctx context.Context, chatID int64, name string) (int64, error) {
	type request struct {
		ChatID int64  `json:"chat_id"`
		Name   string `json:"name"`
	}
	var created struct {
		ThreadID int64 `json:"message_thread_id"`
	}
	if err := client.call(ctx, "createForumTopic", request{ChatID: chatID, Name: name}, &created); err != nil {
		return 0, err
	}
	if created.ThreadID <= 0 {
		return 0, errors.New("createForumTopic answered without a thread id")
	}
	return created.ThreadID, nil
}

// topicErrors are the descriptions, in lower case, of the answers that say the topic itself cannot be written.
var topicErrors = []string{"message thread not found", "topic_deleted", "topic_closed", "topic_id_invalid"}

// IsTopicError reports whether err is Telegram refusing a message because of its topic, not of its content or of a
// failure that would hit every other topic too.
func IsTopicError(err error) bool { return isRefusal(err, topicErrors) }

// goneErrors are the descriptions, in lower case, of the answers that say a message can never be edited again.
var goneErrors = []string{"message to edit not found", "message can't be edited", "message_id_invalid"}

// IsGoneError reports whether err is Telegram refusing an edit because the message was deleted or can no longer be
// edited.
func IsGoneError(err error) bool { return isRefusal(err, goneErrors) }

// isRefusal reports whether err is an answer 400 whose description holds one of texts, which are in lower case.
func isRefusal(err error, texts []string) bool {
	var refused *apiError
	if !errors.As(err, &refused) || refused.status != http.StatusBadRequest && refused.code != http.StatusBadRequest {
		return false
	}
	description := strings.ToLower(refused.description)
	return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(description, text) })
}

// fallenMessages remembers, in memory, the first line of the latest messages that were sent with one, so that an edit
// keeps it. The zero value is ready to use.
type fallenMessages struct {
	mutex sync.Mutex
	lines map[int64]string
	order []int64
}

func (fallen *fallenMessages) keep(messageID int64, line string) {
	fallen.mutex.Lock()
	defer fallen.mutex.Unlock()
	if fallen.lines == nil {
		fallen.lines = map[int64]string{}
	}
	fallen.lines[messageID] = line
	fallen.order = append(fallen.order, messageID)
	if len(fallen.order) > maxFallenMessages {
		delete(fallen.lines, fallen.order[0])
		fallen.order = fallen.order[1:]
	}
}

func (fallen *fallenMessages) line(messageID int64) (string, bool) {
	fallen.mutex.Lock()
	defer fallen.mutex.Unlock()
	line, carries := fallen.lines[messageID]
	return line, carries
}
