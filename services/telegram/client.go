// Package telegram is a minimal Telegram Bot API client: identity check, sending and update polling.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

const (
	pollTimeoutSeconds = 25
	defaultRetryDelay  = time.Second
	maxResponseBytes   = 8 * 1024 * 1024
	// minMaskedTokenLength keeps masking from rewriting short placeholder tokens; real bot tokens are longer.
	minMaskedTokenLength = 8
)

// User is a Telegram account.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	// HasTopicsEnabled is the topics mode of a bot account; getMe reports it.
	HasTopicsEnabled bool `json:"has_topics_enabled"`
}

// Chat identifies a conversation.
type Chat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	// FirstName, LastName and Username name the other side of a private chat.
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	// IsForum is a supergroup with Topics turned on; only getChat reports it.
	IsForum bool `json:"is_forum"`
}

// Entity is a typed span of a message text; Offset and Length count UTF-16 code units.
type Entity struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
}

// MessageOrigin is where a forwarded message came from.
type MessageOrigin struct {
	Type           string `json:"type"`
	SenderUser     *User  `json:"sender_user"`
	SenderUserName string `json:"sender_user_name"`
	SenderChat     *Chat  `json:"sender_chat"`
	Chat           *Chat  `json:"chat"`
}

// Document is a file attached to a message.
type Document struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
	FileName     string `json:"file_name"`
	FileSize     int64  `json:"file_size"`
}

// PhotoSize is one of the sizes Telegram offers of a photo.
type PhotoSize struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FileSize     int64  `json:"file_size"`
}

// ReplyTarget is the message a message replies to.
type ReplyTarget struct {
	MessageID int64 `json:"message_id"`
	// ForumTopicCreated is set when the target is the message that created the topic.
	ForumTopicCreated *ForumTopicCreated `json:"forum_topic_created"`
}

// ForumTopicCreated is what the service message that creates a topic tells about it.
type ForumTopicCreated struct {
	Name string `json:"name"`
}

// Message is a chat message; only the fields the runtime reads are decoded.
type Message struct {
	MessageID       int64    `json:"message_id"`
	Date            int64    `json:"date"`
	MessageThreadID *int64   `json:"message_thread_id"`
	Chat            Chat     `json:"chat"`
	From            *User    `json:"from"`
	Text            string   `json:"text"`
	Entities        []Entity `json:"entities"`
	Caption         string   `json:"caption"`
	CaptionEntities []Entity `json:"caption_entities"`
	// RichMessage is the content of a rich message, which has no Text; richtext.FromBotAPI reads it.
	RichMessage    json.RawMessage `json:"rich_message"`
	Document       *Document       `json:"document"`
	Photo          []PhotoSize     `json:"photo"`
	ReplyToMessage *ReplyTarget    `json:"reply_to_message"`
	// MediaGroupID is shared by the messages of one album.
	MediaGroupID string `json:"media_group_id"`
	// ForumTopicCreated is set on the service message that creates a topic.
	ForumTopicCreated *ForumTopicCreated `json:"forum_topic_created"`
	ForwardOrigin     *MessageOrigin     `json:"forward_origin"`
	// SenderChat is set when a message is sent on behalf of a chat; From is then a placeholder account.
	SenderChat *Chat `json:"sender_chat"`
	// ReplyMarkup is the inline keyboard under the message.
	ReplyMarkup *InlineKeyboardMarkup `json:"reply_markup"`
}

// sentMessage is the part of a sent message the callers read.
type sentMessage struct {
	MessageID int64 `json:"message_id"`
}

// Update is one item of getUpdates.
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

// Client calls the Bot API at BaseURL with a bot token.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	retryDelay time.Duration
	botUserID  atomic.Int64
	// home, when set, chooses the topic of the messages to the home chat; fallen are those that carry a line it put first.
	home   HomeRouter
	fallen fallenMessages
}

// NewClient creates a client; baseURL has no trailing slash.
func NewClient(baseURL, token string) *Client {
	return &Client{baseURL: baseURL, token: token, httpClient: &http.Client{}, retryDelay: defaultRetryDelay}
}

// GetMe validates the token and returns the bot account.
func (client *Client) GetMe(ctx context.Context) (User, error) {
	var user User
	if err := client.call(ctx, "getMe", nil, &user); err != nil {
		return User{}, err
	}
	client.botUserID.Store(user.ID)
	return user, nil
}

// BotUserID is the id of the bot account once GetMe has succeeded, 0 before.
func (client *Client) BotUserID() int64 { return client.botUserID.Load() }

// SendMessage sends text to chatID; a nil threadID targets the General topic.
func (client *Client) SendMessage(ctx context.Context, chatID int64, threadID *int64, text string) error {
	_, err := client.place(ctx, chatID, threadID, text, messageLimit, func(to Destination, content string) (int64, error) {
		return 0, client.call(ctx, "sendMessage", sendMessageRequest{ChatID: chatID, Text: content, ThreadID: to.ThreadID}, nil)
	})
	return err
}

// GetUpdates long-polls for updates with update_id >= offset.
func (client *Client) GetUpdates(ctx context.Context, offset int64, timeoutSeconds int) ([]Update, error) {
	// AllowedUpdates 必須每次帶上：Telegram 沿用最近一次設定的清單，而聊天偵測只要求 message。
	type request struct {
		Offset         int64    `json:"offset"`
		Timeout        int      `json:"timeout"`
		AllowedUpdates []string `json:"allowed_updates"`
	}
	var updates []Update
	payload := request{Offset: offset, Timeout: timeoutSeconds, AllowedUpdates: []string{"message", "callback_query"}}
	if err := client.call(ctx, "getUpdates", payload, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

// Poll delivers updates to handle in order until ctx ends; errors are logged and retried.
func (client *Client) Poll(ctx context.Context, handle func(Update)) {
	var offset int64
	for ctx.Err() == nil {
		updates, err := client.GetUpdates(ctx, offset, pollTimeoutSeconds)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.WarnContext(ctx, "telegram polling failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(client.retryDelay):
			}
			continue
		}
		for _, update := range updates {
			handle(update)
			offset = update.UpdateID + 1
		}
	}
}

// redact turns a transport error into one that never carries the bot token:
// the request URL of a *url.Error is dropped and any remaining token text is masked.
func (client *Client) redact(method string, err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	message := err.Error()
	if len(client.token) >= minMaskedTokenLength {
		message = strings.ReplaceAll(message, client.token, "***")
	}
	return &redactedError{message: method + ": " + message, cause: err}
}

// redactedError is an error whose text has the bot token masked.
type redactedError struct {
	message string
	cause   error
}

func (err *redactedError) Error() string { return err.message }

// Unwrap exposes the URL-free cause so errors.Is still matches context errors.
func (err *redactedError) Unwrap() error { return err.cause }

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
}

// apiError is an answer of the Bot API that is not ok.
type apiError struct {
	status      int
	code        int
	description string
}

func (err *apiError) Error() string {
	return fmt.Sprintf("telegram error (HTTP %d): %s", err.status, err.description)
}

// call posts a JSON request to /bot<token>/<method> and decodes result into target when it is non-nil.
func (client *Client) call(ctx context.Context, method string, payload any, target any) error {
	// 1. 組請求；token 含冒號，路徑直接拼接
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("%s: marshal request: %w", method, err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.baseURL+"/bot"+client.token+"/"+method, body)
	if err != nil {
		return client.redact(method, fmt.Errorf("build request: %w", err))
	}
	request.Header.Set("Content-Type", "application/json")

	// 2. 送出並讀回應
	response, err := client.httpClient.Do(request)
	if err != nil {
		return client.redact(method, err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return client.redact(method, fmt.Errorf("read response: %w", err))
	}

	// 3. 解析並檢查 ok
	return client.decode(method, response.StatusCode, content, target)
}

// decode checks the ok flag of a Bot API response and decodes its result into target when it is non-nil.
func (client *Client) decode(method string, status int, content []byte, target any) error {
	var decoded apiResponse
	if err := json.Unmarshal(content, &decoded); err != nil {
		return client.redact(method, fmt.Errorf("decode response (HTTP %d): %w", status, err))
	}
	if !decoded.OK {
		return client.redact(method, &apiError{status: status, code: decoded.ErrorCode, description: decoded.Description})
	}
	if target != nil {
		if err := json.Unmarshal(decoded.Result, target); err != nil {
			return client.redact(method, fmt.Errorf("decode result: %w", err))
		}
	}
	return nil
}
