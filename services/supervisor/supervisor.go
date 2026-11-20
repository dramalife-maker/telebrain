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

	"telebrain/application/settings/dto"
	"telebrain/controllers/middleware"
	settingsdomain "telebrain/domain/settings"
	"telebrain/routers"
	"telebrain/services/telegram"

	"github.com/gofiber/fiber/v3"
)

const (
	loopbackHost = "127.0.0.1"
	// applyReplyGrace lets the apply response reach the client before its listener closes.
	applyReplyGrace = 150 * time.Millisecond
	shutdownTimeout = 10 * time.Second
)

// Dependencies are the collaborators of a Supervisor.
type Dependencies struct {
	Repository settingsdomain.Repository
	State      *State
	Gate       *ApplyGate
	Console    *routers.Console
	// TelegramBaseURL is the Bot API base URL without a trailing slash.
	TelegramBaseURL string
	// Output receives the setup-mode URL line.
	Output io.Writer
}

// Supervisor runs setup mode or running mode according to the stored settings.
type Supervisor struct {
	Dependencies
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
		setupReason := ""
		switch result.State {
		case settingsdomain.LoadStateLoaded:
		case settingsdomain.LoadStateInvalid:
			setupReason = result.Reason
		default:
			setupReason = dto.NoticeFirstRun
		}

		// 2. 執行該模式直到收到套用請求或結束
		if setupReason == "" {
			fallbackReason, err := supervisor.runRunning(ctx, result.Config)
			if err != nil {
				return err
			}
			setupReason = fallbackReason
		}
		if setupReason != "" {
			if err := supervisor.runSetup(ctx, setupReason); err != nil {
				return err
			}
		}
	}
	return nil
}

// runSetup serves the settings API on a free loopback port until an apply succeeds or ctx ends.
func (supervisor *Supervisor) runSetup(ctx context.Context, reason string) error {
	// 1. 綁空閒 port、啟動設定 API
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(loopbackHost, "0"))
	if err != nil {
		return fmt.Errorf("listen for setup mode: %w", err)
	}
	supervisor.State.enterSetup(reason)
	stop := supervisor.serve(ctx, listener)
	defer stop()
	url := "http://" + listener.Addr().String() + "/?view=settings"
	fmt.Fprintf(supervisor.Output, "setup mode: %s (%s)\n", url, reason)
	slog.WarnContext(ctx, "entered setup mode", "url", url, "reason", reason)

	// 2. 等套用請求；設定可用才回覆成功並離開
	for {
		select {
		case <-ctx.Done():
			return nil
		case request := <-supervisor.Gate.requests:
			if err := supervisor.probe(ctx, nil); err != nil {
				request.result <- err
				continue
			}
			request.result <- nil
			sleepOrDone(ctx, applyReplyGrace)
			return nil
		}
	}
}

// runRunning serves the full runtime. It returns a non-empty reason when the
// listener cannot be bound and setup mode should take over.
func (supervisor *Supervisor) runRunning(ctx context.Context, config settingsdomain.Config) (string, error) {
	// 1. 綁定正式 port
	address := net.JoinHostPort(loopbackHost, strconv.Itoa(int(config.MCP.Port)))
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Sprintf("listen on %s: %v", address, err), nil
	}
	stop := supervisor.serve(ctx, listener)
	defer stop()
	supervisor.State.enterRunning(config.MCP.Port, config.MCP.Token)
	slog.InfoContext(ctx, "running mode ready", "address", address, "brain_agent", config.Brain.Agent)

	// 2. 連線 Telegram：驗證 token、問候主場、開始輪詢
	pollCtx, stopPolling := context.WithCancel(ctx)
	defer stopPolling()
	client := telegram.NewClient(supervisor.TelegramBaseURL, config.Chat.Token)
	if err := supervisor.startTelegram(pollCtx, client, config); err != nil {
		return "", err
	}

	// 3. 等套用請求或結束
	for {
		select {
		case <-ctx.Done():
			return "", nil
		case request := <-supervisor.Gate.requests:
			if err := supervisor.probe(ctx, &config.MCP.Port); err != nil {
				request.result <- err
				continue
			}
			request.result <- nil
			sleepOrDone(ctx, applyReplyGrace)
			return "", nil
		}
	}
}

func (supervisor *Supervisor) startTelegram(ctx context.Context, client *telegram.Client, config settingsdomain.Config) error {
	me, err := client.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("telegram getMe: %w", err)
	}
	slog.InfoContext(ctx, "telegram bot verified", "bot_username", me.Username)

	greeting := fmt.Sprintf("👋 Hi, I'm back。我目前使用：%s", config.Brain.Agent)
	if err := client.SendMessage(ctx, config.Chat.GroupID, config.Chat.HomeThreadID, greeting); err != nil {
		return fmt.Errorf("telegram hello: %w", err)
	}

	go client.Poll(ctx, func(update telegram.Update) {
		slog.DebugContext(ctx, "telegram update received", "update_id", update.UpdateID)
	})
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
		return fmt.Errorf("127.0.0.1:%d 目前無法綁定（可能被其他程式佔用）", port)
	}
	return nil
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
