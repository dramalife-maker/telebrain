package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"time"

	brainquery "telebrain/application/brain/query"
	"telebrain/application/settings/dto"
	"telebrain/controllers/middleware"
	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	settingsdomain "telebrain/domain/settings"
	userclientdomain "telebrain/domain/userclient"
	"telebrain/routers"
	"telebrain/services/hometopics"
	"telebrain/services/telegram"
	todosyncservice "telebrain/services/todosync"

	"github.com/gofiber/fiber/v3"
)

const (
	loopbackHost = "127.0.0.1"
	// applyReplyGrace lets the apply response reach the client before its listener closes.
	applyReplyGrace = 150 * time.Millisecond
	shutdownTimeout = 10 * time.Second
	// defaultVerifyTimeout bounds the Telegram check of an apply in setup mode.
	defaultVerifyTimeout = 10 * time.Second
)

// errNotInSetup answers an apply of unsaved settings while running mode serves.
var errNotInSetup = errors.New("telebrain 已經在執行中，請重新整理頁面")

// Conversation serves the chat of a running configuration.
type Conversation interface {
	// Start begins polling for messages; the returned function ends the polling and the running turns.
	Start(ctx context.Context, config settingsdomain.Config, client *telegram.Client, botUsername string) (stop func())
}

// SyncStarter runs the todo sync loop of a running configuration; the returned function stops it and waits for the
// run in progress.
type SyncStarter interface {
	Start(ctx context.Context, options todosyncservice.Options) (stop func())
}

// UserClientStarter runs the receive task of the Telegram user account of a running configuration; alert is raised once
// when the account session is lost, and the returned function stops the task and waits for it.
type UserClientStarter interface {
	Start(ctx context.Context, alert func(ctx context.Context)) (stop func())
}

// InboxStarter runs the inbox digest of a running configuration once the bot is connected; the returned function stops
// it and waits for the run in progress.
type InboxStarter interface {
	Start(ctx context.Context, config settingsdomain.Config, client *telegram.Client) (stop func())
}

// InterestFeedSeeder creates the default interest feed schedule when it is due.
type InterestFeedSeeder interface {
	Handle(ctx context.Context, config settingsdomain.Config) error
}

// Dependencies are the collaborators of a Supervisor.
type Dependencies struct {
	Repository settingsdomain.Repository
	State      *State
	Gate       *ApplyGate
	Console    *routers.Console
	// MiniApp, when set, is the route set of the Mini App listener that running mode starts while the settings switch it on.
	MiniApp *routers.MiniApp
	// ExternalMCP, when set, is served on its own listener while the settings switch the external gateway on.
	ExternalMCP ExternalGateway
	// Conversation connects the allowed Telegram messages to the brain in running mode.
	Conversation Conversation
	// Sync, when set, runs next to the conversation for as long as running mode lasts, whether or not Telegram connects.
	Sync SyncStarter
	// UserClient, when set, receives the messages of the user account once the bot is connected.
	UserClient UserClientStarter
	// Inbox, when set, runs the inbox digest and sends its confirmation lists to the home chat.
	Inbox InboxStarter
	// HomeTopics, when set, stores the topics the home chat is split into when it is a private chat in topics mode; without
	// it the home chat is not split.
	HomeTopics hometopic.Repository
	// InterestFeed, when set, is asked to create the default interest feed schedule each time running mode has started;
	// that covers the start of the process and every apply of settings, which restarts running mode.
	InterestFeed InterestFeedSeeder
	// BrainInfo, when set, tells which agent the home conversation runs with for the greeting.
	BrainInfo BrainInfo
	// TelegramBaseURL is the Bot API base URL without a trailing slash.
	TelegramBaseURL string
	// Output receives the setup-mode URL line.
	Output io.Writer
	// VerifyTimeout bounds the Telegram check of an apply in setup mode; zero is the default.
	VerifyTimeout time.Duration
}

// BrainInfo reads the agent and model the brain of the home conversation runs with.
type BrainInfo interface {
	Handle(ctx context.Context) (brainquery.Info, error)
}

// setupCause is why setup mode takes over; the zero value is no reason to.
type setupCause struct {
	reason string
	// occupiedPort is the configured port that could not be bound, nil for every other reason.
	occupiedPort *uint16
}

// Supervisor runs setup mode or running mode according to the stored settings.
type Supervisor struct {
	Dependencies
	menu menuButton
}

// New creates the supervisor.
func New(dependencies Dependencies) *Supervisor {
	return &Supervisor{Dependencies: dependencies}
}

// Run serves until ctx ends. Settings that are missing or unusable put the
// process in setup mode; a successful apply restarts the loop with the new
// settings. It returns an error when the running mode cannot start.
func (supervisor *Supervisor) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		// 1. 載入設定，決定模式
		result, err := supervisor.Repository.Load(ctx)
		if err != nil {
			return fmt.Errorf("load settings: %w", err)
		}
		var cause setupCause
		switch result.State {
		case settingsdomain.LoadStateLoaded:
		case settingsdomain.LoadStateInvalid:
			cause.reason = result.Reason
		default:
			cause.reason = dto.NoticeFirstRun
		}

		// 2. 執行該模式直到收到套用請求或結束
		if cause.reason == "" {
			fallback, err := supervisor.runRunning(ctx, result.Config)
			if err != nil {
				return err
			}
			cause = fallback
		}
		if cause.reason != "" {
			if err := supervisor.runSetup(ctx, cause); err != nil {
				return err
			}
		}
	}
	return nil
}

// runSetup serves the settings API on a free loopback port until an apply succeeds or ctx ends.
func (supervisor *Supervisor) runSetup(ctx context.Context, cause setupCause) error {
	// 1. 綁空閒 port、啟動設定 API
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(loopbackHost, "0"))
	if err != nil {
		return fmt.Errorf("listen for setup mode: %w", err)
	}
	supervisor.State.enterSetup(cause, listener.Addr().String())
	stop := supervisor.serve(ctx, listener)
	defer stop()
	url := "http://" + listener.Addr().String() + "/?view=settings"
	fmt.Fprintf(supervisor.Output, "setup mode: %s (%s)\n", url, cause.reason)
	slog.WarnContext(ctx, "entered setup mode", "url", url, "reason", cause.reason)
	supervisor.State.announceSetup(url)

	// 2. 等套用請求；設定可用、Telegram 也接受才回覆成功並離開
	for {
		select {
		case <-ctx.Done():
			return nil
		case request := <-supervisor.Gate.requests:
			var err error
			if request.unsaved != nil {
				err = supervisor.storeVerified(ctx, *request.unsaved)
			} else if err = supervisor.probe(ctx, nil); err == nil {
				err = supervisor.verifyStoredSettings(ctx)
			}
			if err != nil {
				request.result <- err
				continue
			}
			request.result <- nil
			sleepOrDone(ctx, applyReplyGrace)
			return nil
		}
	}
}

// runRunning serves the full runtime. It returns a cause when the listener cannot be bound and setup mode should
// take over.
func (supervisor *Supervisor) runRunning(ctx context.Context, config settingsdomain.Config) (setupCause, error) {
	// 1. 綁定正式 port
	address := net.JoinHostPort(loopbackHost, strconv.Itoa(int(config.MCP.Port)))
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		port := config.MCP.Port
		return setupCause{reason: fmt.Sprintf("listen on %s: %v", address, err), occupiedPort: &port}, nil
	}
	stop := supervisor.serve(ctx, listener)
	defer stop()
	supervisor.State.enterRunning(config.MCP.Port, config.MCP.Token)
	slog.InfoContext(ctx, "running mode ready", "address", address, "brain_agent", config.Brain.Agent)

	defer supervisor.startMiniApp(ctx, config)()
	defer supervisor.startExternalMCP(ctx, config)()

	// 2. 待辦同步與 Telegram 無關，running 模式一開始就啟動
	if supervisor.Sync != nil {
		defer supervisor.Sync.Start(ctx, todosyncservice.Options{})()
	}

	// 3. 連線 Telegram：驗證 token、補齊主場的主題、開始輪詢
	client := telegram.NewClient(supervisor.TelegramBaseURL, config.Chat.Token)
	botUsername, status, err := supervisor.verifyTelegram(ctx, client, config)
	if err != nil {
		return setupCause{}, err
	}
	if status == chat.PrivateTopicsReady {
		supervisor.splitHome(ctx, client, config)
	}
	stopConversation := supervisor.Conversation.Start(ctx, config, client, botUsername)
	defer stopConversation()
	supervisor.menu.apply(ctx, client, config)

	// 4. 使用者帳號收訊；失效告警送主場
	if supervisor.UserClient != nil {
		defer supervisor.UserClient.Start(ctx, func(ctx context.Context) {
			if err := client.SendMessage(ctx, config.Chat.GroupID, config.Chat.HomeThreadID, userclientdomain.AlertSessionLost); err != nil {
				slog.WarnContext(ctx, "could not send the user client session alert", "error", err)
			}
		})()
	}

	// 5. 收件匣 digest；確認清單與失敗通知送主場
	if supervisor.Inbox != nil {
		defer supervisor.Inbox.Start(ctx, config, client)()
	}

	// 6. 問候主場：問候是對外宣告就緒，必須在上面所有元件都附掛完成之後
	if err := supervisor.greet(ctx, client, config); err != nil {
		return setupCause{}, err
	}

	supervisor.State.completeStartup()
	supervisor.seedInterestFeed(ctx, config)

	// 7. 等套用請求或結束
	for {
		select {
		case <-ctx.Done():
			return setupCause{}, nil
		case request := <-supervisor.Gate.requests:
			if request.unsaved != nil {
				request.result <- errNotInSetup
				continue
			}
			if err := supervisor.probe(ctx, &config.MCP.Port); err != nil {
				request.result <- err
				continue
			}
			request.result <- nil
			sleepOrDone(ctx, applyReplyGrace)
			return setupCause{}, nil
		}
	}
}

// seedInterestFeed creates the default interest feed schedule when it is due; a failure is only logged and the next start
// tries again.
func (supervisor *Supervisor) seedInterestFeed(ctx context.Context, config settingsdomain.Config) {
	if supervisor.InterestFeed == nil {
		return
	}
	if err := supervisor.InterestFeed.Handle(ctx, config); err != nil {
		slog.WarnContext(ctx, "could not create the default interest feed schedule", "error", err)
	}
}

// splitHome makes the topics of the home chat that are missing and has client send each message to the topic of its
// kind. When the stored topics cannot be read the home chat stays as it is for this run.
func (supervisor *Supervisor) splitHome(ctx context.Context, client *telegram.Client, config settingsdomain.Config) {
	if supervisor.HomeTopics == nil {
		return
	}
	home := hometopics.Home{ChatID: config.Chat.GroupID, ThreadID: config.Chat.HomeThreadID}
	topics, err := hometopics.Open(ctx, client, supervisor.HomeTopics, home, nil)
	if err != nil {
		slog.ErrorContext(ctx, "could not read the home topics, the home chat is not split", "error", err)
		return
	}
	client.UseHomeRouter(topics)
	topics.Fill(ctx)
}

// verifyTelegram checks the bot token and the home group and returns the username of the bot and what the home group
// allows.
func (supervisor *Supervisor) verifyTelegram(ctx context.Context, client *telegram.Client, config settingsdomain.Config) (string, chat.TopicsStatus, error) {
	me, err := client.GetMe(ctx)
	if err != nil {
		return "", chat.TopicsUnavailable, fmt.Errorf("telegram getMe: %w", err)
	}
	slog.InfoContext(ctx, "telegram bot verified", "bot_username", me.Username)
	status, err := client.Preflight(ctx, config.Chat.GroupID, me)
	if err != nil {
		return "", status, fmt.Errorf("telegram preflight: %w", err)
	}
	return me.Username, status, nil
}

// storeVerified stores unsaved settings only when running mode can start on them: Telegram accepts them and their port
// can be bound. Its error is shown to the operator.
func (supervisor *Supervisor) storeVerified(ctx context.Context, unsaved unsavedSettings) error {
	if err := supervisor.verifySettings(ctx, unsaved.config); err != nil {
		return err
	}
	if port := unsaved.config.MCP.Port; !supervisor.State.IsPortAvailable(port) {
		return portUnavailable(port)
	}
	if err := unsaved.store(ctx); err != nil {
		slog.ErrorContext(ctx, "could not store the first-run settings", "error", err)
		return errors.New("寫入設定失敗，請查看日誌")
	}
	return nil
}

// verifyStoredSettings verifies the stored settings with verifySettings.
func (supervisor *Supervisor) verifyStoredSettings(ctx context.Context) error {
	result, err := supervisor.Repository.Load(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	return supervisor.verifySettings(ctx, result.Config)
}

// verifySettings asks Telegram about the bot token and the home chat of config, which running mode cannot start
// without. Its error is shown to the operator.
func (supervisor *Supervisor) verifySettings(ctx context.Context, config settingsdomain.Config) error {
	timeout := supervisor.VerifyTimeout
	if timeout <= 0 {
		timeout = defaultVerifyTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := telegram.NewClient(supervisor.TelegramBaseURL, config.Chat.Token)
	me, err := client.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("bot token 驗證失敗：%w", err)
	}
	if _, err := client.Preflight(ctx, config.Chat.GroupID, me); err != nil {
		return fmt.Errorf("主場聊天檢查失敗（確認聊天 ID 正確，bot 已加入該群組，或你已先傳訊息給 bot）：%w", err)
	}
	return nil
}

// helloText is the startup greeting: it names the brain the home conversation runs with, by the rule of GET /api/brain.
// The agent and model of the settings stand in when BrainInfo is unset or cannot read the conversation.
func (supervisor *Supervisor) helloText(ctx context.Context, config settingsdomain.Config) string {
	if supervisor.BrainInfo != nil {
		info, err := supervisor.BrainInfo.Handle(ctx)
		if err == nil {
			return brainquery.HelloText(config, info)
		}
		slog.WarnContext(ctx, "could not read the brain of the home conversation for the greeting", "error", err)
	}
	return brainquery.HelloText(config, brainquery.ConfigInfo(config))
}

// greet sends the startup greeting to the home chat.
func (supervisor *Supervisor) greet(ctx context.Context, client *telegram.Client, config settingsdomain.Config) error {
	if err := client.SendMessage(ctx, config.Chat.GroupID, config.Chat.HomeThreadID, supervisor.helloText(ctx, config)); err != nil {
		return fmt.Errorf("telegram hello: %w", err)
	}
	return nil
}

// probe checks that the stored settings can start the running mode; boundPort is exempt from the availability check.
func (supervisor *Supervisor) probe(ctx context.Context, boundPort *uint16) error {
	result, err := supervisor.Repository.Load(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	switch result.State {
	case settingsdomain.LoadStateEmpty:
		return errors.New(dto.NoticeFirstRun)
	case settingsdomain.LoadStateInvalid:
		return errors.New(result.Reason)
	}
	port := result.Config.MCP.Port
	isBound := boundPort != nil && *boundPort == port
	if !isBound && !supervisor.State.IsPortAvailable(port) {
		return portUnavailable(port)
	}
	return nil
}

func portUnavailable(port uint16) error {
	return fmt.Errorf("127.0.0.1:%d 目前無法綁定（可能被其他程式佔用）", port)
}

// serve starts the HTTP server on listener and returns the function that stops it gracefully.
// The server also stops when ctx ends.
func (supervisor *Supervisor) serve(ctx context.Context, listener net.Listener) func() {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	supervisor.Console.Register(app)
	gracefulCtx, stopServing := context.WithCancel(ctx)
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		err := app.Listener(listener, fiber.ListenConfig{
			DisableStartupMessage: true,
			GracefulContext:       gracefulCtx,
			ShutdownTimeout:       shutdownTimeout,
		})
		if err != nil {
			slog.Error("http server stopped", "error", err)
		}
	}()
	return func() {
		stopServing()
		<-serveDone
	}
}

func sleepOrDone(ctx context.Context, duration time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(duration):
	}
}
