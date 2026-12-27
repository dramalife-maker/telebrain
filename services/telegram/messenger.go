package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"telebrain/domain/chat"
)

const (
	// messageLimit is the longest text of one Telegram message.
	messageLimit    = 4096
	notModifiedText = "message is not modified"
	parseModeHTML   = "HTML"
)

// Messenger writes messages with the Bot API.
type Messenger struct {
	client *Client
}

var _ chat.Messenger = (*Messenger)(nil)

// NewMessenger creates a messenger on client.
func NewMessenger(client *Client) *Messenger { return &Messenger{client: client} }

// MaxMessageLength implements chat.Messenger.
func (messenger *Messenger) MaxMessageLength() int { return messageLimit }

type replyParameters struct {
	MessageID int64 `json:"message_id"`
	// AllowMissing sends the message also when the one it replies to is not found in its topic.
	AllowMissing bool `json:"allow_sending_without_reply,omitempty"`
}

// replyIn is reply as it is sent to a destination.
func replyIn(to Destination, reply *replyParameters) *replyParameters {
	if reply == nil {
		return nil
	}
	return &replyParameters{MessageID: reply.MessageID, AllowMissing: to.Placed}
}

type sendMessageRequest struct {
	ChatID          int64            `json:"chat_id"`
	Text            string           `json:"text"`
	ThreadID        *int64           `json:"message_thread_id,omitempty"`
	ParseMode       string           `json:"parse_mode,omitempty"`
	ReplyParameters *replyParameters `json:"reply_parameters,omitempty"`
	Silent          bool             `json:"disable_notification,omitempty"`
}

type richMessage struct {
	Blocks   json.RawMessage `json:"blocks,omitempty"`
	Markdown string          `json:"markdown,omitempty"`
}

type sendRichMessageRequest struct {
	ChatID          int64            `json:"chat_id"`
	RichMessage     richMessage      `json:"rich_message"`
	ThreadID        *int64           `json:"message_thread_id,omitempty"`
	ReplyParameters *replyParameters `json:"reply_parameters,omitempty"`
}

// Send implements chat.Messenger.
func (messenger *Messenger) Send(ctx context.Context, request chat.SendRequest) (string, error) {
	chatID, err := strconv.ParseInt(request.ChatID, 10, 64)
	if err != nil {
		return "", fmt.Errorf("不合法的 chat id %q: %w", request.ChatID, err)
	}
	threadID := apiThreadID(request.ThreadID)
	var reply *replyParameters
	if request.ReplyToMessageID != nil {
		if replyID, err := strconv.ParseInt(*request.ReplyToMessageID, 10, 64); err == nil {
			reply = &replyParameters{MessageID: replyID}
		}
	}

	limit := messageLimit
	if request.Format == chat.FormatRichMessage {
		limit = unjoinable
	}
	messageID, err := messenger.client.place(ctx, chatID, threadID, request.Text, limit, func(to Destination, content string) (int64, error) {
		var sent sentMessage
		if request.Format == chat.FormatRichMessage {
			payload := sendRichMessageRequest{ChatID: chatID, RichMessage: resolveRichMessage(content), ThreadID: to.ThreadID, ReplyParameters: replyIn(to, reply)}
			err := messenger.client.call(ctx, "sendRichMessage", payload, &sent)
			return sent.MessageID, err
		}
		payload := sendMessageRequest{ChatID: chatID, Text: content, ThreadID: to.ThreadID, ReplyParameters: replyIn(to, reply)}
		if request.Format == chat.FormatHTML {
			payload.ParseMode = parseModeHTML
		}
		err := messenger.client.call(ctx, "sendMessage", payload, &sent)
		return sent.MessageID, err
	})
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(messageID, 10), nil
}

// resolveRichMessage sends text starting with "[" as blocks when it is a JSON array of typed objects, else as Markdown.
func resolveRichMessage(text string) richMessage {
	if strings.HasPrefix(strings.TrimLeft(text, " \t\r\n"), "[") {
		var blocks []struct {
			Type string `json:"type"`
		}
		trimmed := strings.TrimSpace(text)
		if json.Unmarshal([]byte(trimmed), &blocks) == nil && allTyped(blocks) {
			return richMessage{Blocks: json.RawMessage(bytes.Clone([]byte(trimmed)))}
		}
	}
	return richMessage{Markdown: text}
}

func allTyped(blocks []struct {
	Type string `json:"type"`
},
) bool {
	for _, block := range blocks {
		if block.Type == "" {
			return false
		}
	}
	return true
}

type editMessageRequest struct {
	ChatID    int64  `json:"chat_id"`
	MessageID int64  `json:"message_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

// Edit implements chat.Messenger.
func (messenger *Messenger) Edit(ctx context.Context, chatID, messageID, text string, format chat.Format) error {
	chatNumber, messageNumber, err := parseIDs(chatID, messageID)
	if err != nil {
		return err
	}
	payload := editMessageRequest{ChatID: chatNumber, MessageID: messageNumber, Text: messenger.client.editedText(messageNumber, text)}
	if format == "html" {
		payload.ParseMode = parseModeHTML
	}
	if err := messenger.client.call(ctx, "editMessageText", payload, nil); err != nil {
		if strings.Contains(err.Error(), notModifiedText) {
			return nil
		}
		return err
	}
	return nil
}

type deleteMessageRequest struct {
	ChatID    int64 `json:"chat_id"`
	MessageID int64 `json:"message_id"`
}

// Delete implements chat.Messenger.
func (messenger *Messenger) Delete(ctx context.Context, chatID, messageID string) error {
	chatNumber, messageNumber, err := parseIDs(chatID, messageID)
	if err != nil {
		return err
	}
	return messenger.client.call(ctx, "deleteMessage", deleteMessageRequest{ChatID: chatNumber, MessageID: messageNumber}, nil)
}

func parseIDs(chatID, messageID string) (int64, int64, error) {
	chatNumber, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("不合法的 chat id %q: %w", chatID, err)
	}
	messageNumber, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("不合法的 message id %q: %w", messageID, err)
	}
	return chatNumber, messageNumber, nil
}

// apiThreadID is the message_thread_id to send; General and an unparsable id are omitted.
func apiThreadID(threadID *string) *int64 {
	if threadID == nil || *threadID == "1" {
		return nil
	}
	parsed, err := strconv.ParseInt(*threadID, 10, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

var _ chat.FileSender = (*Messenger)(nil)

// SendFile implements chat.FileSender.
func (messenger *Messenger) SendFile(ctx context.Context, request chat.SendFileRequest) (string, error) {
	chatNumber, err := strconv.ParseInt(request.ChatID, 10, 64)
	if err != nil {
		return "", fmt.Errorf("不合法的 chat id %q: %w", request.ChatID, err)
	}
	sent, err := messenger.client.SendDocument(ctx, chatNumber, apiThreadID(request.ThreadID), request.Path, request.Caption)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(sent, 10), nil
}
