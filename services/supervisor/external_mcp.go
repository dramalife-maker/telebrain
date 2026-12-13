package supervisor

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"

	"golang.org/x/net/netutil"
)

const (
	gatewayReadTimeout  = 10 * time.Second
	gatewayWriteTimeout = 60 * time.Second
	gatewayIdleTimeout  = 15 * time.Second
	gatewayHeaderBytes  = 16 << 10
	// gatewayConnectionLimit is how many connections are served at once; further ones wait.
	gatewayConnectionLimit = 256
	gatewayShutdownTimeout = 2 * time.Second
)

// ExternalGateway is what the listener of the external MCP gateway serves.
type ExternalGateway interface {
	// Handler answers the requests whose Host is among allowedHosts; salutation is how the owner is addressed, blank when
	// no salutation is set.
	Handler(allowedHosts []string, salutation string) http.Handler
	// KeepPurging deletes the old records of the gateway until ctx is done.
	KeepPurging(ctx context.Context)
}

// startExternalMCP runs the listener of the external MCP gateway when the settings switch it on and returns the function
// that stops it. The listener is its own net/http server bound to 127.0.0.1 only; a failure to start is reported in the
// status and the log and nothing else stops.
func (supervisor *Supervisor) startExternalMCP(ctx context.Context, config settingsdomain.Config) (stop func()) {
	gatewayConfig := config.MCPGateway
	cleared := func() { supervisor.State.setGateway(runtimedomain.GatewayStatus{}) }
	if !gatewayConfig.Enabled || supervisor.ExternalMCP == nil {
		cleared()
		return func() {}
	}
	address := net.JoinHostPort(loopbackHost, strconv.Itoa(int(gatewayConfig.Port)))
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		slog.ErrorContext(ctx, "external mcp listener did not start", "address", address, "error", err)
		supervisor.State.setGateway(runtimedomain.GatewayStatus{Enabled: true, Error: err.Error()})
		return cleared
	}
	salutation := ""
	if stored := config.Brain.OperatorSalutation; stored != nil {
		salutation = *stored
	}
	server := &http.Server{
		Handler:        supervisor.ExternalMCP.Handler(gatewayConfig.AllowedHosts, salutation),
		ReadTimeout:    gatewayReadTimeout,
		WriteTimeout:   gatewayWriteTimeout,
		IdleTimeout:    gatewayIdleTimeout,
		MaxHeaderBytes: gatewayHeaderBytes,
	}
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		if err := server.Serve(netutil.LimitListener(listener, gatewayConnectionLimit)); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("external mcp listener stopped", "error", err)
		}
	}()
	purging, stopPurging := context.WithCancel(ctx)
	purgeDone := make(chan struct{})
	go func() {
		defer close(purgeDone)
		supervisor.ExternalMCP.KeepPurging(purging)
	}()
	supervisor.State.setGateway(runtimedomain.GatewayStatus{Enabled: true, Address: address})
	slog.InfoContext(ctx, "external mcp listener ready", "address", address, "allowed_hosts", gatewayConfig.AllowedHosts)
	return func() {
		stopPurging()
		closing, cancel := context.WithTimeout(context.Background(), gatewayShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(closing); err != nil {
			_ = server.Close()
		}
		<-serveDone
		<-purgeDone
		cleared()
	}
}
