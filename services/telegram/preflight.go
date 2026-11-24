package telegram

import (
	"context"
	"log/slog"

	"telebrain/domain/chat"
)

// chatMember is the part of a chat member the preflight reads.
type chatMember struct {
	Status          string `json:"status"`
	CanManageTopics bool   `json:"can_manage_topics"`
}

// Preflight checks what the bot can do in chat chatID, the home chat, and logs the outcome: a forum needs the bot as an
// administrator that can manage topics (an error otherwise), any other chat only warns that task topics cannot be
// opened. me is the bot account.
func (client *Client) Preflight(ctx context.Context, chatID int64, me User) (chat.TopicsStatus, error) {
	var home Chat
	if err := client.call(ctx, "getChat", chatRequest{ChatID: chatID}, &home); err != nil {
		return chat.TopicsUnavailable, err
	}
	var member chatMember
	if err := client.call(ctx, "getChatMember", chatMemberRequest{ChatID: chatID, UserID: me.ID}, &member); err != nil {
		return chat.TopicsUnavailable, err
	}
	isOwner := member.Status == "creator"
	isAdministrator := isOwner || member.Status == "administrator"
	status, err := chat.ClassifyGroup(chatID, chat.GroupFacts{
		IsForum: home.IsForum, IsPrivate: home.Type == "private", BotTopicsEnabled: me.HasTopicsEnabled,
		IsAdministrator: isAdministrator, CanManageTopics: isOwner || (isAdministrator && member.CanManageTopics),
	})
	if err != nil {
		return status, err
	}
	switch status {
	case chat.TopicsReady:
		slog.InfoContext(ctx, "group check passed: topics can be opened", "chat_id", chatID)
	case chat.PrivateTopicsReady:
		slog.InfoContext(ctx, "private chat topics mode is on: /task can open topics here", "chat_id", chatID)
	default:
		slog.WarnContext(ctx, "group_id cannot open task topics: not a forum, or a private chat without BotFather topics mode; startup continues", "chat_id", chatID)
	}
	return status, nil
}

type chatRequest struct {
	ChatID int64 `json:"chat_id"`
}

type chatMemberRequest struct {
	ChatID int64 `json:"chat_id"`
	UserID int64 `json:"user_id"`
}
