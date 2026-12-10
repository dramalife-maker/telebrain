package brain

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/heartbeat"
)

// RunHeartbeat runs one heartbeat turn on the main conversation, the session the user talks to. It sends no placeholder; a
// reply is sent unless it is HEARTBEAT_OK or nothing at all. A session that is answering a message is not disturbed.
// A failure is only logged.
func (brain *Brain) RunHeartbeat(ctx context.Context, text string) heartbeat.Outcome {
	chatID := strconv.FormatInt(brain.options.GroupID, 10)
	var threadID *string
	if brain.options.HomeThreadID != nil {
		thread := strconv.FormatInt(*brain.options.HomeThreadID, 10)
		threadID = &thread
	}
	if brain.Busy(chatID, threadID) {
		return heartbeat.Busy
	}
	active, err := brain.ensureSlot(ctx, chatID, threadID, false)
	if err != nil {
		slog.ErrorContext(ctx, "heartbeat could not get the main session", "chat_id", chatID, "error", err)
		return heartbeat.Failed
	}
	outcome, timedOut := brain.heartbeatTurn(ctx, active, chatID, threadID, text)
	if timedOut {
		brain.removeSlot(ctx, chatID, threadID)
		if _, err := brain.ensureSlot(ctx, chatID, threadID, true); err != nil {
			slog.ErrorContext(ctx, "could not reopen the main session after a timeout", "chat_id", chatID, "error", err)
		}
	}
	return outcome
}

// heartbeatTurn prompts the session while holding its turn; timedOut is true when the prompt timed out.
func (brain *Brain) heartbeatTurn(ctx context.Context, active *slot, chatID string, threadID *string, text string) (outcome heartbeat.Outcome, timedOut bool) {
	if !active.turn.TryLock() {
		return heartbeat.Busy, false
	}
	defer active.turn.Unlock()
	active.mutex.Lock()
	active.streamed, active.isStreaming = nil, true
	active.mutex.Unlock()
	_, promptErr := active.session.Prompt(domain.WithRunKind(ctx, domain.RunHeartbeat), text)
	brain.syncRecord(ctx, active)
	if promptErr != nil {
		active.mutex.Lock()
		active.streamed, active.isStreaming = nil, false
		active.mutex.Unlock()
		slog.ErrorContext(ctx, "heartbeat turn failed", "chat_id", chatID, "error", promptErr)
		var timeout *domain.TimeoutError
		return heartbeat.Failed, errors.As(promptErr, &timeout) && timeout.Phase == domain.PhasePrompt
	}
	resolved := brain.takeReply(chatID, threadID, active)
	active.mutex.Lock()
	active.isStreaming = false
	active.mutex.Unlock()
	if (resolved.text == noReplyFallback && len(resolved.files) == 0) || heartbeat.IsSilentReply(resolved.text, len(resolved.files) > 0) {
		return heartbeat.Silent, false
	}
	return brain.deliverHeartbeat(ctx, chatID, threadID, resolved), false
}

// deliverHeartbeat sends the reply and then its files to the main conversation; Failed when anything could not be sent.
func (brain *Brain) deliverHeartbeat(ctx context.Context, chatID string, threadID *string, reply resolvedReply) heartbeat.Outcome {
	messenger := brain.options.Messenger
	text := reply.text
	if reply.format != chat.FormatRichMessage {
		text = Fit(text, messenger.MaxMessageLength())
	}
	outcome := heartbeat.Delivered
	if _, err := messenger.Send(ctx, chat.SendRequest{ChatID: chatID, ThreadID: threadID, Text: text, Format: reply.format}); err != nil {
		slog.ErrorContext(ctx, "heartbeat could not send its reply", "error", err)
		outcome = heartbeat.Failed
	}
	for _, file := range reply.files {
		err := errNoFileSender
		if brain.options.Files != nil {
			_, err = brain.options.Files.SendFile(ctx, chat.SendFileRequest{ChatID: chatID, ThreadID: threadID, Path: file.Path, Caption: file.Caption})
		}
		if err != nil {
			slog.ErrorContext(ctx, "heartbeat could not send a file", "file", FileDisplayName(file.Path), "error", err)
			outcome = heartbeat.Failed
		}
	}
	return outcome
}
