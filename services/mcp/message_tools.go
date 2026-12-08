package mcp

import (
	"context"
	"fmt"
	"strings"

	"telebrain/domain/chat"
	"telebrain/domain/relay"
	"telebrain/domain/schedule"
)

// ReplyQueue takes the replies the agent sends.
type ReplyQueue interface {
	Put(chatID string, threadID *string, text, format string)
}

var _ ReplyQueue = (*relay.Relay)(nil)

// TargetSettings tells the chats nothing may be sent to.
type TargetSettings interface {
	Handle(ctx context.Context) (schedule.Settings, error)
}

// refusedTarget is the answer of a tool that would send to the chat, "" when it may. Without settings every chat may be
// sent to; settings that cannot be read refuse.
func refusedTarget(ctx context.Context, settings TargetSettings, chatID string) string {
	if settings == nil {
		return ""
	}
	stored, err := settings.Handle(ctx)
	switch {
	case err != nil:
		return "錯誤：讀不到設定，沒有送出。"
	case stored.IsCoworkerChat(chatID):
		return "錯誤：" + schedule.CoworkerTarget
	default:
		return ""
	}
}

// MessageTools is the send_message tool.
type MessageTools struct {
	queue   ReplyQueue
	targets TargetSettings
}

// Refusing sets what tells the chats the tool must not send to and returns the tool.
func (tools *MessageTools) Refusing(targets TargetSettings) *MessageTools {
	tools.targets = targets
	return tools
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
func (tools *MessageTools) Send(ctx context.Context, arguments SendMessageArguments) string {
	chatID := strings.TrimSpace(string(arguments.ChatID))
	if chatID == "" {
		return "錯誤：chat_id 不能是空的。"
	}
	if refusal := refusedTarget(ctx, tools.targets, chatID); refusal != "" {
		return refusal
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
