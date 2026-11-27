package telegram

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	settingsdomain "telebrain/domain/settings"
)

// DefaultDetectTimeout bounds each Telegram request of a chat detection.
const DefaultDetectTimeout = 10 * time.Second

// detectUpdateLimit is the most updates one getUpdates answers with.
const detectUpdateLimit = 100

// ChatDetector detects the chats of a bot for the first-run setup.
type ChatDetector struct {
	baseURL string
	timeout time.Duration
}

var _ settingsdomain.ChatDetector = (*ChatDetector)(nil)

// NewChatDetector creates a detector over the Bot API at baseURL; a zero timeout is DefaultDetectTimeout.
func NewChatDetector(baseURL string, timeout time.Duration) *ChatDetector {
	if timeout <= 0 {
		timeout = DefaultDetectTimeout
	}
	return &ChatDetector{baseURL: baseURL, timeout: timeout}
}

// DetectChats implements settings.ChatDetector.
func (detector *ChatDetector) DetectChats(ctx context.Context, token string) (settingsdomain.ChatDetection, error) {
	client := NewClient(detector.baseURL, token)

	// 1. getMe 驗證 token
	meContext, cancelMe := context.WithTimeout(ctx, detector.timeout)
	defer cancelMe()
	bot, err := client.GetMe(meContext)
	if err != nil {
		return settingsdomain.ChatDetection{}, classifyDetectError(err)
	}

	// 2. 讀尚未確認的訊息
	updatesContext, cancelUpdates := context.WithTimeout(ctx, detector.timeout)
	defer cancelUpdates()
	updates, err := client.peekMessageUpdates(updatesContext)
	if err != nil {
		return settingsdomain.ChatDetection{}, classifyDetectError(err)
	}

	return settingsdomain.ChatDetection{BotUsername: bot.Username, Chats: seenChats(updates)}, nil
}

// peekMessageUpdates reads the pending message updates. It sends no offset, so none of them is acknowledged and the
// runtime still receives them.
func (client *Client) peekMessageUpdates(ctx context.Context) ([]Update, error) {
	type request struct {
		Limit          int      `json:"limit"`
		Timeout        int      `json:"timeout"`
		AllowedUpdates []string `json:"allowed_updates"`
	}
	var updates []Update
	if err := client.call(ctx, "getUpdates", request{Limit: detectUpdateLimit, AllowedUpdates: []string{"message"}}, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

// classifyDetectError wraps err with the settings failure it stands for. A webhook only makes getUpdates answer 409;
// getMe never does.
func classifyDetectError(err error) error {
	kind := settingsdomain.ErrTelegramUnreachable
	var answer *apiError
	if errors.As(err, &answer) {
		code := answer.code
		if code == 0 {
			code = answer.status
		}
		switch code {
		case http.StatusUnauthorized, http.StatusNotFound:
			kind = settingsdomain.ErrBotTokenRejected
		case http.StatusConflict:
			kind = settingsdomain.ErrBotWebhookActive
		}
	}
	return fmt.Errorf("%w: %w", kind, err)
}

// seenChats keeps the latest message of every private chat and group, newest first. The sender of a chat is that of
// its latest message sent by a person.
func seenChats(updates []Update) []settingsdomain.SeenChat {
	// 1. 依時間排序訊息；同一秒以收到順序為準
	messages := make([]*Message, 0, len(updates))
	for _, update := range updates {
		if update.Message != nil {
			messages = append(messages, update.Message)
		}
	}
	slices.SortStableFunc(messages, func(a, b *Message) int { return cmp.Compare(a.Date, b.Date) })

	// 2. 由新到舊，每個聊天取第一則，傳送者取第一則真人訊息
	chats := []settingsdomain.SeenChat{}
	positions := map[int64]int{}
	for _, message := range slices.Backward(messages) {
		kind := settingsdomain.SeenChatKind(message.Chat.Type)
		if kind != settingsdomain.SeenChatPrivate && kind != settingsdomain.SeenChatGroup && kind != settingsdomain.SeenChatSupergroup {
			continue
		}
		position, isSeen := positions[message.Chat.ID]
		if !isSeen {
			position = len(chats)
			positions[message.Chat.ID] = position
			chats = append(chats, settingsdomain.SeenChat{ChatID: message.Chat.ID, Kind: kind, Title: seenChatTitle(message.Chat), LastAt: time.Unix(message.Date, 0)})
		}
		sender := message.From
		if chats[position].FromID == nil && sender != nil && !sender.IsBot && message.SenderChat == nil {
			chats[position].FromID = &sender.ID
			chats[position].FromName = personName(sender.FirstName, sender.LastName, sender.Username)
		}
	}
	return chats
}

func seenChatTitle(chat Chat) string {
	title := strings.TrimSpace(chat.Title)
	if chat.Type == string(settingsdomain.SeenChatPrivate) {
		title = personName(chat.FirstName, chat.LastName, chat.Username)
	}
	if title == "" {
		return strconv.FormatInt(chat.ID, 10)
	}
	return title
}

// personName is the full name, or the username when there is no name.
func personName(firstName, lastName, username string) string {
	if full := strings.TrimSpace(strings.TrimSpace(firstName) + " " + strings.TrimSpace(lastName)); full != "" {
		return full
	}
	return strings.TrimSpace(username)
}
