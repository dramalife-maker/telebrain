package mcp

import (
	"context"
	"fmt"
	"strings"

	"telebrain/domain/chat"
	"telebrain/domain/relay"
)

// ReplyQueue takes the replies the agent sends.
type ReplyQueue interface {
	Put(chatID string, threadID *string, text, format string)
}

var _ ReplyQueue = (*relay.Relay)(nil)

// MessageTools is the send_message tool.
type MessageTools struct {
	queue ReplyQueue
}

// NewMessageTools creates the tool on queue.
func NewMessageTools(queue ReplyQueue) *MessageTools { return &MessageTools{queue: queue} }

// SendMessageArguments are the arguments of send_message.
type SendMessageArguments struct {
	ChatID   FlexibleID `json:"chat_id"`
	Text     string     `json:"text"`
	ThreadID FlexibleID `json:"thread_id"`
	Format   *string    `json:"format"`
}

// Send queues the reply of the conversation; the brain delivers it when the turn ends.
func (tools *MessageTools) Send(_ context.Context, arguments SendMessageArguments) string {
	chatID := strings.TrimSpace(string(arguments.ChatID))
	if chatID == "" {
		return "錯誤：chat_id 不能是空的。"
	}
	label := string(chat.DetectFormat(arguments.Text))
	if arguments.Format != nil {
		label = *arguments.Format
	}
	format, isValid := relay.NormalizeFormat(label)
	if !isValid {
		return fmt.Sprintf("錯誤：format 只能是 [\"plain\", \"html\", \"richMessage\"]（markdown 會當成 richMessage），收到 %q。", label)
	}
	var threadID *string
	if arguments.ThreadID != "" {
		thread := string(arguments.ThreadID)
		threadID = &thread
	}
	tools.queue.Put(chatID, threadID, arguments.Text, format)
	return "已排入回覆。"
}
