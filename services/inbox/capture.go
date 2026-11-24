package inbox

import (
	"context"
	"log/slog"

	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

// SessionChecker tells whether a file holds a session that can be reopened.
type SessionChecker interface{ Valid(path string) bool }

// Capture is the userclient.Consumer that stores the messages the inbox listens to. The settings are read for every
// message, so a whitelist change applies to the next one.
type Capture struct {
	Settings    settingsdomain.Repository
	Sessions    SessionChecker
	SessionPath string
	// FeedOverride is true when the inbox test feed stands in for the MTProto session.
	FeedOverride bool
	Store        *Store
}

// Observe implements userclient.Consumer. A message that is not captured, or that cannot be stored, is skipped.
func (capture *Capture) Observe(ctx context.Context, message userclient.Observed) {
	result, err := capture.Settings.Load(ctx)
	if err != nil {
		slog.WarnContext(ctx, "inbox capture could not read the settings", "error", err)
		return
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return
	}
	inbox := result.Config.Inbox
	if !domain.Active(inbox.UserClientConfigured, !capture.FeedOverride && capture.Sessions.Valid(capture.SessionPath), capture.FeedOverride) {
		return
	}
	record, captured := domain.ShouldCapture(inbox, message)
	if !captured {
		return
	}
	outcome, err := capture.Store.Append(record)
	switch {
	case err != nil:
		slog.WarnContext(ctx, "inbox capture could not store the message", "chat_id", message.ChatID, "message_id", message.MessageID, "error", err)
	case outcome == Skipped:
		slog.DebugContext(ctx, "inbox capture skipped a message it already holds", "chat_id", message.ChatID, "message_id", message.MessageID)
	}
}
