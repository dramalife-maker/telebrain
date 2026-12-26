package conversation

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/hometopic"
	"telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/studio"
	"telebrain/services/brain"
	"telebrain/services/scheduler"
	studioservice "telebrain/services/studio"
	"telebrain/services/telegram"
)

// StudioStarter runs the studio manager of the running configuration; the returned function stops it.
type StudioStarter interface {
	Start(ctx context.Context, options studioservice.Options) (stop func())
}

// StudioSetup is what the running service needs for the studios: the manager they run in and the notices the brain is
// given; the zero value runs no studio.
type StudioSetup struct {
	Manager StudioStarter
	Notices brain.StudioNotices
	// HomeMessages keeps the owner's messages of the main conversation, which the coordinator hands to the studios;
	// nil keeps none.
	HomeMessages HomeMessageStore
	// Decisions reads the decisions that wait for the owner and DecisionNotices remembers the message that shows them;
	// without both the owner gets no such message.
	Decisions       DecisionReader
	DecisionNotices studio.DecisionNoticeStore
}

// DecisionReader reads the studio decisions that wait for the owner, the one asked first at the top.
type DecisionReader interface {
	Decisions(ctx context.Context) ([]studio.Decision, error)
}

// WithStudios sets the studios the service runs and returns service; call it before Start.
func (service *Service) WithStudios(setup StudioSetup) *Service {
	service.studios = setup
	return service
}

// projectLister lists the projects for the studios, nil when the service has no project use cases.
func (service *Service) projectLister() brain.ProjectLister {
	if service.projects.List == nil {
		return nil
	}
	return service.projects.List
}

// studioRules makes the gate of a studio session: its folder and the projects of its studio count, when the service has
// the project use cases.
func (service *Service) studioRules() func(folder string, projectIDs []int64) scheduler.RunRules {
	lister := service.projectLister()
	return func(folder string, projectIDs []int64) scheduler.RunRules {
		return brain.NewHomeGate(folder, projectIDs, lister, service.audit)
	}
}

// startStudios runs the studio manager with the data folder, the rules and the tool server of the running configuration,
// the brain as the one its notices go to and notice for the decisions that wait; the returned function stops it.
func (service *Service) startStudios(ctx context.Context, server agent.MCPServer, notifier studioservice.Notifier, claimHandover func(cited []int64) error, claimStop func(cited []int64) (func(), error), notice *studioservice.DecisionNotice) (stop func()) {
	if service.studios.Manager == nil {
		return func() {}
	}
	server.Token = ""
	return service.studios.Manager.Start(ctx, studioservice.Options{
		DataDir: service.homes.DataDir(), Rules: service.studioRules(), Projects: service.projectLister(), MCPServer: server, Notifier: notifier, Notice: notice, ClaimHandover: claimHandover, ClaimStop: claimStop, Limits: studio.DefaultLimits, Tick: studioservice.DefaultTick,
	})
}

// decisionNotice is the message in the operator home that shows the decisions that wait, nil without what it needs. A
// new one sounds inside the reminder hours only.
func (service *Service) decisionNotice(config settingsdomain.Config, client *telegram.Client) *studioservice.DecisionNotice {
	if service.studios.Decisions == nil || service.studios.DecisionNotices == nil {
		return nil
	}
	home := config.Chat.GroupID
	return studioservice.NewDecisionNotice(studioservice.NoticeOptions{
		Waiting: service.studios.Decisions.Decisions, Store: service.studios.DecisionNotices,
		Channel: noticeChannel{client: client, chatID: home, threadID: config.Chat.HomeThreadID}, ChatID: home, MiniAppURL: noticeMiniAppURL(config),
		Audible: func(ctx context.Context, now time.Time) bool { return reminder.Open(service.latest(ctx, config), now) }, Now: time.Now,
	})
}

// noticeMiniAppURL is the address a button of the notice opens; "" while the Mini App is off or has no public URL, and in
// a group: a private chat has a positive id, and Telegram allows such a button only there.
func noticeMiniAppURL(config settingsdomain.Config) string {
	if config.Chat.GroupID <= 0 || !config.MiniApp.Enabled {
		return ""
	}
	return strings.TrimSpace(config.MiniApp.PublicURL)
}

// latest is the stored settings, running when they cannot be read.
func (service *Service) latest(ctx context.Context, running settingsdomain.Config) settingsdomain.Config {
	if service.heartbeat.Settings == nil {
		return running
	}
	loaded, err := service.heartbeat.Settings.Load(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the reminder hours; the ones telebrain started with are used", "error", err)
	}
	if err != nil || loaded.State != settingsdomain.LoadStateLoaded {
		return running
	}
	return loaded.Config
}

// noticeChannel writes the notice of the waiting decisions to the operator home.
type noticeChannel struct {
	client   *telegram.Client
	chatID   int64
	threadID *int64
}

// SendNotice implements studioservice.NoticeChannel.
func (channel noticeChannel) SendNotice(ctx context.Context, view studio.NoticeView, silent bool) (int64, error) {
	if silent {
		return channel.client.SendInlineKeyboardQuietly(hometopic.To(ctx, hometopic.Studio), channel.chatID, channel.threadID, view.Text, noticeKeyboard(view))
	}
	return channel.client.SendInlineKeyboard(hometopic.To(ctx, hometopic.Studio), channel.chatID, channel.threadID, view.Text, noticeKeyboard(view))
}

// EditNotice implements studioservice.NoticeChannel.
func (channel noticeChannel) EditNotice(ctx context.Context, messageID int64, view studio.NoticeView) error {
	err := channel.client.EditMessageText(ctx, channel.chatID, messageID, view.Text, noticeKeyboard(view))
	if telegram.IsGoneError(err) {
		return fmt.Errorf("%w: %w", studioservice.ErrMessageGone, err)
	}
	return err
}

func noticeKeyboard(view studio.NoticeView) telegram.InlineKeyboardMarkup {
	if view.Button == nil {
		return telegram.InlineKeyboardMarkup{}
	}
	return telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{
		{Text: view.Button.Label, WebApp: &telegram.WebAppInfo{URL: view.Button.URL}},
	}}}
}
