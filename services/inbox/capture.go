package inbox

import (
	"context"
	"log/slog"
	"strings"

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
	// Auto tells the messages of the owner's account that automatic asking sent: they are not the owner speaking and are not
	// captured. nil treats every message of the owner's account as the owner's.
	Auto domain.OutboundRepository
}

// Captures is whether the inbox takes message under the saved settings: it is active and domain.ShouldCapture accepts
// the message. A question automatic asking sent counts here although Observe does not store it.
func (capture *Capture) Captures(ctx context.Context, message userclient.Observed) bool {
	_, captured := capture.recordOf(ctx, message)
	return captured
}

// recordOf is the record the saved settings make of message; ok is false when the inbox does not take it.
func (capture *Capture) recordOf(ctx context.Context, message userclient.Observed) (record domain.Record, ok bool) {
	result, err := capture.Settings.Load(ctx)
	if err != nil {
		slog.WarnContext(ctx, "inbox capture could not read the settings", "error", err)
		return domain.Record{}, false
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return domain.Record{}, false
	}
	inbox := result.Config.Inbox
	if !domain.Active(inbox.UserClientConfigured, !capture.FeedOverride && capture.Sessions.Valid(capture.SessionPath), capture.FeedOverride) {
		return domain.Record{}, false
	}
	return domain.ShouldCapture(inbox, message)
}

// Observe implements userclient.Consumer. A message that is not captured, or that cannot be stored, is skipped.
func (capture *Capture) Observe(ctx context.Context, message userclient.Observed) {
	record, captured := capture.recordOf(ctx, message)
	if !captured {
		return
	}
	if capture.sentByAutoAsk(ctx, message) {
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

// sentByAutoAsk is whether message is a question automatic asking sent from the owner's account. A failure to ask is
// answered as no: the message is then captured as the owner's, which at worst holds back one question.
func (capture *Capture) sentByAutoAsk(ctx context.Context, message userclient.Observed) bool {
	if capture.Auto == nil || !message.Outgoing {
		return false
	}
	text := ""
	if message.Text != nil {
		text = *message.Text
	}
	matched, err := capture.Auto.MatchAuto(ctx, message.ChatID, message.MessageID, strings.TrimSpace(text))
	if err != nil {
		slog.WarnContext(ctx, "inbox capture could not tell whether the message is an automatic question", "chat_id", message.ChatID, "message_id", message.MessageID, "error", err)
		return false
	}
	return matched
}
