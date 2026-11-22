package userclient

import (
	"context"
	"errors"
	"log/slog"
	"sync"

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
		inbox := result.Config.Inbox
		if result.State != settingsdomain.LoadStateLoaded || inbox.UserClientAPIID == nil || inbox.UserClientAPIHash == "" {
			return 0, "", errNoCredentials
		}
		return *inbox.UserClientAPIID, inbox.UserClientAPIHash, nil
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
	Options     Options
}

// Start runs the receive task until stop is called; alert is raised once when the session is lost. The task ends by
// itself when the user client is not configured or has no valid session.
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
		receiver.Run(runCtx)
	}()
	return func() {
		cancel()
		running.Wait()
	}
}

// ready reports whether the settings configure the user client and the session file can be reopened.
func (service *Service) ready(ctx context.Context) bool {
	result, err := service.Settings.Load(ctx)
	return err == nil && result.State == settingsdomain.LoadStateLoaded && result.Config.Inbox.UserClientConfigured && service.Sessions.Valid(service.SessionPath)
}

// LogConsumer writes every observed message to the log: where it came from, never its text.
type LogConsumer struct{}

// Observe implements userclient.Consumer.
func (LogConsumer) Observe(ctx context.Context, message userclient.Observed) {
	slog.InfoContext(ctx, "user client observed a message",
		"chat_id", message.ChatID, "message_id", message.MessageID, "is_group", message.IsGroup, "outgoing", message.Outgoing,
		"thread_id", message.ThreadID, "chat_title", message.ChatTitle, "mentions_operator", message.MentionsOperator)
}
