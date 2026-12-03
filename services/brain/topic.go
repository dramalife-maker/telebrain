package brain

import (
	"context"
	"fmt"
	"log/slog"

	"telebrain/domain/command"
)

const (
	closeTopicFailedPrefix    = "關閉 topic 失敗："
	deleteSessionFailedPrefix = "topic 已在 Telegram 關閉，但刪除 session 失敗："
)

// SessionDeleter removes the session record of a conversation.
type SessionDeleter interface {
	Handle(ctx context.Context, chatID string, threadID *string) error
}

// CloseTopic ends the topic a conversation runs in: a running turn is cancelled first, the topic is closed (a
// private chat deletes it), then the live session is closed and its record deleted so a later message opens a
// new session. General and the home thread are refused. The result is the text to answer the user with.
func (brain *Brain) CloseTopic(ctx context.Context, chatID string, threadID *string) string {
	if threadID == nil {
		return command.CloseUsage
	}
	if brain.isMainChat(chatID, threadID) {
		return command.CloseHomeRejected
	}
	if active := brain.getSlot(chatID, threadID); active != nil {
		brain.awaitTurn(ctx, active, chatID)
	}
	if err := brain.options.Topics.CloseThread(ctx, chatID, *threadID); err != nil {
		slog.ErrorContext(ctx, "could not close the topic", "chat_id", chatID, "thread_id", *threadID, "error", err)
		return closeTopicFailedPrefix + err.Error()
	}
	brain.closeLive(ctx, chatID, threadID, false)
	if err := brain.options.SessionDeleter.Handle(ctx, chatID, threadID); err != nil {
		slog.ErrorContext(ctx, "could not delete the session record of a closed topic", "chat_id", chatID, "thread_id", *threadID, "error", err)
		return deleteSessionFailedPrefix + err.Error()
	}
	return fmt.Sprintf("已關閉 topic（thread=%s）。", *threadID)
}

// awaitTurn cancels the running turn of active, if any, and returns once the turn has ended.
func (brain *Brain) awaitTurn(ctx context.Context, active *slot, chatID string) {
	if !active.turn.TryLock() {
		if err := active.session.Cancel(ctx); err != nil {
			slog.WarnContext(ctx, "could not cancel the running turn", "chat_id", chatID, "error", err)
		}
		active.turn.Lock()
	}
	active.turn.Unlock()
}
