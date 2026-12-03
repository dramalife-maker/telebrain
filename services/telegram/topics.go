package telegram

import (
	"context"
	"fmt"
	"strconv"

	"telebrain/domain/chat"
)

var _ chat.TopicManager = (*Messenger)(nil)

type forumTopicRequest struct {
	ChatID   int64 `json:"chat_id"`
	ThreadID int64 `json:"message_thread_id"`
}

// CloseThread implements chat.TopicManager: a private chat (positive chat id) deletes the topic with
// deleteForumTopic, a forum supergroup closes it with closeForumTopic.
func (messenger *Messenger) CloseThread(ctx context.Context, chatID, threadID string) error {
	chatNumber, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return fmt.Errorf("不合法的 chat id %q: %w", chatID, err)
	}
	threadNumber, err := strconv.ParseInt(threadID, 10, 64)
	if err != nil {
		return fmt.Errorf("不合法的 thread id %q: %w", threadID, err)
	}
	method := "closeForumTopic"
	if chatNumber > 0 {
		method = "deleteForumTopic"
	}
	return messenger.client.call(ctx, method, forumTopicRequest{ChatID: chatNumber, ThreadID: threadNumber}, nil)
}
