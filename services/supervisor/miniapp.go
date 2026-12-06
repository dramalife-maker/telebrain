package supervisor

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	miniappctrl "telebrain/controllers/miniapp"
	"telebrain/domain/miniapp"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

const (
	miniAppReadTimeout     = 10 * time.Second
	miniAppWriteTimeout    = 60 * time.Second
	miniAppIdleTimeout     = 60 * time.Second
	miniAppConnectionLimit = 256
	miniAppShutdownTimeout = 2 * time.Second
)

// startMiniApp runs the Mini App listener when the settings switch it on and returns the function that stops it. The
// listener is bound to 127.0.0.1 only; a failure to start is reported in the status and the log and nothing else stops.
// Stopping closes its connections and drops every token it granted.
func (supervisor *Supervisor) startMiniApp(ctx context.Context, config settingsdomain.Config) (stop func()) {
	miniAppConfig := config.MiniApp
	if !miniAppConfig.Enabled || supervisor.MiniApp == nil {
		supervisor.State.setMiniApp(runtimedomain.MiniAppStatus{})
		return func() {}
	}
	address := net.JoinHostPort(loopbackHost, strconv.Itoa(int(miniAppConfig.Port)))
	failed := func(err error) func() {
		slog.ErrorContext(ctx, "mini app listener did not start", "address", address, "error", err)
		supervisor.State.setMiniApp(runtimedomain.MiniAppStatus{Enabled: true, Error: err.Error()})
		return func() { supervisor.State.setMiniApp(runtimedomain.MiniAppStatus{}) }
	}
	publicURL, err := url.Parse(miniAppConfig.PublicURL)
	if err != nil || publicURL.Host == "" {
		return failed(fmt.Errorf("對外網址無法使用：%q", miniAppConfig.PublicURL))
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return failed(err)
	}

	gateway := miniapp.NewGateway(config.Chat.Token, config.Chat.AdminID, miniapp.DefaultPolicy())
	controller := miniappctrl.NewController(gateway, miniappctrl.Options{AllowedHost: strings.ToLower(publicURL.Host)})
	app := fiber.New(fiber.Config{
		ErrorHandler: controller.ErrorHandler,
		BodyLimit:    miniappctrl.BodyLimit,
		ReadTimeout:  miniAppReadTimeout,
		WriteTimeout: miniAppWriteTimeout,
		IdleTimeout:  miniAppIdleTimeout,
		Concurrency:  miniAppConnectionLimit,
	})
	supervisor.MiniApp.Register(app, controller)
	gracefulCtx, stopServing := context.WithCancel(ctx)
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		if err := app.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true, GracefulContext: gracefulCtx, ShutdownTimeout: miniAppShutdownTimeout}); err != nil {
			slog.Error("mini app listener stopped", "error", err)
		}
	}()
	supervisor.State.setMiniApp(runtimedomain.MiniAppStatus{Enabled: true, Address: address})
	slog.InfoContext(ctx, "mini app listener ready", "address", address, "public_host", publicURL.Host)
	return func() {
		stopServing()
		<-serveDone
		gateway.Close()
		supervisor.State.setMiniApp(runtimedomain.MiniAppStatus{})
	}
}
