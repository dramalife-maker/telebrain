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

// ReceiveDocument downloads the document of a message into .brain/temp of the working directory of its session.
type ReceiveDocument struct {
	fetcher    attachment.Fetcher
	repository attachment.Repository
	now        func() time.Time
}

// NewReceiveDocument creates the command; now is time.Now in production.
func NewReceiveDocument(fetcher attachment.Fetcher, repository attachment.Repository, now func() time.Time) *ReceiveDocument {
	return &ReceiveDocument{fetcher: fetcher, repository: repository, now: now}
}

// Handle downloads the document of message into the temp directory under cwd, records the download and returns the
// notice that goes before the agent prompt: the stored file for a download, attachment.FailureNotice for a failed
// one, nothing for a message without a document. A download that could not be recorded still counts.
func (command *ReceiveDocument) Handle(ctx context.Context, cwd string, message chat.IncomingMessage) string {
	if message.Attachment == nil {
		return ""
	}
	target, err := attachment.NewTarget(cwd, message.MessageID, message.Attachment.FileName)
	if err != nil {
		slog.WarnContext(ctx, "could not place the attachment", "chat_id", message.ConversationID, "error", err)
		return attachment.FailureNotice
	}
	if err := os.MkdirAll(target.Dir, directoryMode); err != nil {
		slog.WarnContext(ctx, "could not create the attachment directory", "chat_id", message.ConversationID, "error", err)
		return attachment.FailureNotice
	}
	if err := command.fetcher.Fetch(ctx, message.Attachment.FileID, target.Path); err != nil {
		slog.WarnContext(ctx, "could not download the attachment", "chat_id", message.ConversationID, "error", err)
		return attachment.FailureNotice
	}
	command.record(ctx, target, message)
	return attachment.Notice(target.Name)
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
