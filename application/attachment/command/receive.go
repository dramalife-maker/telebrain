// Package command holds the use cases that download the documents users upload and clean the downloads up.
package command

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"time"

	"telebrain/domain/attachment"
	"telebrain/domain/chat"
)

const directoryMode = 0o755

// ReceiveDocument downloads the document or photo of a message into .brain/temp of the working directory of its session.
type ReceiveDocument struct {
	fetcher    attachment.Fetcher
	fallback   attachment.Fallback
	repository attachment.Repository
	now        func() time.Time
}

// NewReceiveDocument creates the command; now is time.Now in production.
func NewReceiveDocument(fetcher attachment.Fetcher, repository attachment.Repository, now func() time.Time) *ReceiveDocument {
	return &ReceiveDocument{fetcher: fetcher, repository: repository, now: now}
}

// WithFallback sets how a document the platform refuses for its size is fetched instead; without one that download fails.
func (command *ReceiveDocument) WithFallback(fallback attachment.Fallback) *ReceiveDocument {
	command.fallback = fallback
	return command
}

// Handle downloads the attachment of message into the temp directory under cwd, records the download and returns the
// notice that goes before the agent prompt: the stored file for a download, the failure notice for a failed one,
// nothing for a message without an attachment. imagePath is the absolute path of a stored photo and blank otherwise.
// A download that could not be recorded still counts.
func (command *ReceiveDocument) Handle(ctx context.Context, cwd string, message chat.IncomingMessage) (notice, imagePath string) {
	if message.Attachment == nil {
		return "", ""
	}
	failure := attachment.FailureNotice
	if message.Attachment.IsPhoto {
		failure = attachment.PhotoFailureNotice
	}
	target, err := attachment.NewTarget(cwd, message.MessageID, message.Attachment.FileName)
	if err != nil {
		slog.WarnContext(ctx, "could not place the attachment", "chat_id", message.ConversationID, "error", err)
		return failure, ""
	}
	if err := os.MkdirAll(target.Dir, directoryMode); err != nil {
		slog.WarnContext(ctx, "could not create the attachment directory", "chat_id", message.ConversationID, "error", err)
		return failure, ""
	}
	if err := command.fetch(ctx, message, target.Path); err != nil {
		slog.WarnContext(ctx, "could not download the attachment", "chat_id", message.ConversationID, "error", err)
		return failure, ""
	}
	command.record(ctx, target, message)
	if message.Attachment.IsPhoto {
		return attachment.PhotoNotice(target.Path), target.Path
	}
	return attachment.Notice(target.Path), ""
}

// fetch downloads the document to path; one the platform refuses for its size goes through the fallback when there is
// one, and the refusal is the error when the fallback fails too.
func (command *ReceiveDocument) fetch(ctx context.Context, message chat.IncomingMessage, path string) error {
	err := command.fetcher.Fetch(ctx, message.Attachment.FileID, path)
	if err == nil || command.fallback == nil || !attachment.IsTooBig(err) {
		return err
	}
	chatID, chatErr := strconv.ParseInt(message.ConversationID, 10, 64)
	messageID, messageErr := strconv.ParseInt(message.MessageID, 10, 64)
	senderID, senderErr := strconv.ParseInt(message.SenderID, 10, 64)
	if chatErr != nil || messageErr != nil || senderErr != nil {
		return err
	}
	source := attachment.Source{
		ChatID: chatID, IsGroup: message.IsGroup, MessageID: messageID, SenderID: senderID, SentAt: message.SentAt,
		FileName: message.Attachment.OriginalName, Size: message.Attachment.Size,
	}
	if fallbackErr := command.fallback.FetchMessage(ctx, source, path); fallbackErr != nil {
		slog.WarnContext(ctx, "the user client could not fetch the oversized attachment", "chat_id", message.ConversationID, "error", fallbackErr)
		_ = os.Remove(path)
		return err
	}
	return nil
}

// record writes the download record; a failure is logged because the file is stored either way.
func (command *ReceiveDocument) record(ctx context.Context, target attachment.Target, message chat.IncomingMessage) {
	chatID, err := strconv.ParseInt(message.ConversationID, 10, 64)
	if err != nil {
		slog.WarnContext(ctx, "could not record the download: chat id is not a number", "chat_id", message.ConversationID)
		return
	}
	var threadID *int64
	if message.ThreadID != nil {
		parsed, err := strconv.ParseInt(*message.ThreadID, 10, 64)
		if err != nil {
			slog.WarnContext(ctx, "could not record the download: thread id is not a number", "chat_id", message.ConversationID, "thread_id", *message.ThreadID)
			return
		}
		threadID = &parsed
	}
	err = command.repository.Add(ctx, attachment.Download{
		ChatID: chatID, ThreadID: threadID, MessageID: message.MessageID, FileName: target.Name,
		AbsolutePath: target.Path, TelegramFileID: message.Attachment.FileID, DownloadedAt: command.now(),
	})
	if err != nil {
		slog.WarnContext(ctx, "could not record the download", "chat_id", message.ConversationID, "error", err)
	}
}
