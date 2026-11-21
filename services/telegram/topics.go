package telegram

import (
	"context"
	"fmt"
	"strconv"

	"telebrain/domain/chat"
)

// topicNameLimit is the most characters of a forum topic name.
const topicNameLimit = 128

var _ chat.TopicManager = (*Messenger)(nil)

type createForumTopicRequest struct {
	ChatID int64  `json:"chat_id"`
	Name   string `json:"name"`
}

type forumTopic struct {
	ThreadID int64 `json:"message_thread_id"`
}

// OpenThread implements chat.TopicManager with createForumTopic; the title is cut to 128 characters.
func (messenger *Messenger) OpenThread(ctx context.Context, chatID, title string) (string, error) {
	chatNumber, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return "", fmt.Errorf("不合法的 chat id %q: %w", chatID, err)
	}
	name := []rune(title)
	if len(name) > topicNameLimit {
		name = name[:topicNameLimit]
	}
	var created forumTopic
	if err := messenger.client.call(ctx, "createForumTopic", createForumTopicRequest{ChatID: chatNumber, Name: string(name)}, &created); err != nil {
		return "", err
	}
	return strconv.FormatInt(created.ThreadID, 10), nil
}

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
