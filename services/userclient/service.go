package userclient

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

// errNoCredentials is a user client without the api_id and api_hash saved in the settings.
var errNoCredentials = errors.New("user client credentials are not configured")

// SettingsCredentials reads the api_id and api_hash from the stored settings.
func SettingsCredentials(settings settingsdomain.Repository) Credentials {
	return func(ctx context.Context) (int32, string, error) {
		result, err := settings.Load(ctx)
		if err != nil {
			return 0, "", err
		}
		settingsInbox := result.Config.Inbox
		if result.State != settingsdomain.LoadStateLoaded || settingsInbox.UserClientAPIID == nil || settingsInbox.UserClientAPIHash == "" {
			return 0, "", errNoCredentials
		}
		return *settingsInbox.UserClientAPIID, settingsInbox.UserClientAPIHash, nil
	}
}

// SessionChecker tells whether a file holds a session that can be reopened.
type SessionChecker interface{ Valid(path string) bool }

// Disabler turns the user client off in the settings.
type Disabler interface {
	Handle(ctx context.Context) error
}

// Service runs the receive task of the user account for as long as running mode lasts.
type Service struct {
	Connect     userclient.Connect
	Consumer    userclient.Consumer
	Hub         *userclient.Hub
	Settings    settingsdomain.Repository
	Sessions    SessionChecker
	SessionPath string
	Disabler    Disabler
	// FeedOverride stands the inbox test feed in for the MTProto session: the receive task then needs no session file.
	FeedOverride bool
	Options      Options
}

// Start runs the receive task until stop is called; alert is raised once when the session is lost. While the user
// client is not configured or has no valid session the task does not run; every completed login starts it again on the
// session that login saved.
func (service *Service) Start(ctx context.Context, alert func(ctx context.Context)) (stop func()) {
	runCtx, cancel := context.WithCancel(ctx)
	receiver := &Receiver{
		Connect: service.Connect, Consumer: service.Consumer, Hub: service.Hub,
		Ready:   service.ready,
		Disable: service.Disabler.Handle,
		Alert:   alert,
		Options: service.Options,
	}
	var running sync.WaitGroup
	running.Add(1)
	go func() {
		defer running.Done()
		for runCtx.Err() == nil {
			receiveUntilLogin(runCtx, receiver, service.Hub.NextLogin())
		}
	}()
	return func() {
		cancel()
		running.Wait()
	}
}

// receiveUntilLogin runs receiver and returns when ctx ends or login is closed, after the receiver has ended.
func receiveUntilLogin(ctx context.Context, receiver *Receiver, login <-chan struct{}) {
	receiveCtx, stopReceiving := context.WithCancel(ctx)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		receiver.Run(receiveCtx)
	}()
	defer func() {
		stopReceiving()
		<-ended
	}()
	select {
	case <-ctx.Done():
	case <-login:
	}
}

// ready reports whether the settings configure the user client and the session file can be reopened, or the test feed
// stands in for it.
func (service *Service) ready(ctx context.Context) bool {
	result, err := service.Settings.Load(ctx)
	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		return false
	}
	sessionValid := !service.FeedOverride && service.Sessions.Valid(service.SessionPath)
	return inbox.Active(result.Config.Inbox.UserClientConfigured, sessionValid, service.FeedOverride)
}

// LogConsumer writes every observed message to the log: where it came from and how it is addressed to the operator,
// never its text.
type LogConsumer struct {
	// Captured, when set, tells whether the inbox takes the message; without it the line says false.
	Captured func(ctx context.Context, message userclient.Observed) bool
}

// Observe implements userclient.Consumer.
func (consumer LogConsumer) Observe(ctx context.Context, message userclient.Observed) {
	slog.InfoContext(ctx, "user client observed a message",
		"chat_id", message.ChatID, "message_id", message.MessageID, "is_group", message.IsGroup, "outgoing", message.Outgoing,
		"thread_id", optionalValue(message.ThreadID), "chat_title", optionalValue(message.ChatTitle), "mentions_operator", message.MentionsOperator,
		"replies_to_operator", message.RepliesToOperator, "mentioned", message.Mentioned,
		"rich", message.Rich, "has_at", message.HasAt, "entity_kinds", strings.Join(message.EntityKinds, ","), "media_kind", optionalValue(message.MediaKind), "media_ttl_seconds", message.MediaTTLSeconds,
		"captured", consumer.Captured != nil && consumer.Captured(ctx, message))
}

// optionalValue is the text of the value pointer points to, and empty for nil.
func optionalValue[Value any](pointer *Value) string {
	if pointer == nil {
		return ""
	}
	return fmt.Sprint(*pointer)
}
