// Package mcpgateway serves outside AI agents: the only door of the external MCP listener.
package mcpgateway

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"telebrain/domain/mcpclient"
	"telebrain/services/mcp"
)

// Limits of one client and one request.
const (
	// RateLimit is how many requests a client may send within RateWindow.
	RateLimit  = 60
	RateWindow = time.Minute
	// MaxBodyBytes is the longest request body.
	MaxBodyBytes = 64 << 10
	// refusalLines is how many refused requests (421, 403 and 401) are logged within refusalWindow.
	refusalLines  = 20
	refusalWindow = time.Minute
)

// Gateway checks the path, host, Origin, token, rate and size of a request and hands it to the tools with its client on the
// context.
type Gateway struct {
	clients mcpclient.Repository
	hosts   map[string]bool
	next    http.Handler
	now     func() time.Time

	mutex sync.Mutex
	// recent are the times of the requests of each client within the last RateWindow.
	recent map[int64][]time.Time
	// refusalsFrom starts the window that refusalsLogged and refusalsSkipped count.
	refusalsFrom                    time.Time
	refusalsLogged, refusalsSkipped int
}

// NewGateway creates the gateway in front of next; allowedHosts are the Host headers it answers, and now is time.Now in
// production.
func NewGateway(clients mcpclient.Repository, allowedHosts []string, next http.Handler, now func() time.Time) *Gateway {
	hosts := make(map[string]bool, len(allowedHosts))
	for _, host := range allowedHosts {
		hosts[strings.ToLower(host)] = true
	}
	return &Gateway{clients: clients, hosts: hosts, next: next, now: now, recent: map[int64][]time.Time{}}
}

// ServeHTTP implements http.Handler. No answer redirects.
func (gateway *Gateway) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	if request.URL.Path != "/mcp" && request.URL.Path != "/mcp/" {
		refuse(response, http.StatusNotFound)
		return
	}
	if !gateway.hosts[strings.ToLower(request.Host)] {
		gateway.warnRefused(ctx, "external mcp request for a host that is not allowed", "host", request.Host, "has_origin", request.Header.Get("Origin") != "")
		refuse(response, http.StatusMisdirectedRequest)
		return
	}
	// a browser names the page that sends a request; an AI client calling from its own server sends none
	if origin := request.Header.Get("Origin"); origin != "" {
		gateway.warnRefused(ctx, "external mcp request with an Origin header", "origin", origin)
		refuse(response, http.StatusForbidden)
		return
	}

	client, status := gateway.authenticate(request)
	if status != http.StatusOK {
		if status == http.StatusUnauthorized {
			gateway.warnRefused(ctx, "external mcp request with no valid token")
			response.Header().Set("WWW-Authenticate", "Bearer")
		}
		refuse(response, status)
		return
	}
	if !gateway.admit(client.ID) {
		slog.WarnContext(ctx, "external mcp client over its rate limit", "client", client.Name)
		refuse(response, http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, MaxBodyBytes+1))
	if err != nil {
		refuse(response, http.StatusBadRequest)
		return
	}
	if len(body) > MaxBodyBytes {
		refuse(response, http.StatusRequestEntityTooLarge)
		return
	}
	request.Body = io.NopCloser(bytes.NewReader(body))

	slog.InfoContext(ctx, "external mcp request", "client", client.Name)
	gateway.next.ServeHTTP(response, request.WithContext(mcp.WithExternalClient(ctx, client)))
}

// warnRefused writes the warn line of a refused request: at most refusalLines within refusalWindow. The ones beyond that
// are counted, and the first refusal of a later window is preceded by one line with that count.
func (gateway *Gateway) warnRefused(ctx context.Context, message string, attributes ...any) {
	gateway.mutex.Lock()
	now, skipped := gateway.now(), 0
	if now.Sub(gateway.refusalsFrom) >= refusalWindow {
		skipped = gateway.refusalsSkipped
		gateway.refusalsFrom, gateway.refusalsLogged, gateway.refusalsSkipped = now, 0, 0
	}
	logged := gateway.refusalsLogged < refusalLines
	if logged {
		gateway.refusalsLogged++
	} else {
		gateway.refusalsSkipped++
	}
	gateway.mutex.Unlock()

	if skipped > 0 {
		slog.WarnContext(ctx, "external mcp refusals that were not logged", "skipped", skipped)
	}
	if logged {
		slog.WarnContext(ctx, message, attributes...)
	}
}

// refuse answers a request that is not served and closes its connection.
func refuse(response http.ResponseWriter, status int) {
	response.Header().Set("Connection", "close")
	http.Error(response, http.StatusText(status), status)
}

// authenticate finds the enabled client of the bearer token and records its use; the status is 200, 401, or 500 when the
// clients cannot be read.
func (gateway *Gateway) authenticate(request *http.Request) (mcpclient.Client, int) {
	token, isBearer := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !isBearer || !strings.HasPrefix(token, mcpclient.TokenPrefix) {
		return mcpclient.Client{}, http.StatusUnauthorized
	}
	client, found, err := gateway.clients.FindByTokenHash(request.Context(), mcpclient.HashOf(token))
	if err != nil {
		slog.ErrorContext(request.Context(), "could not look up an external mcp token", "error", err)
		return mcpclient.Client{}, http.StatusInternalServerError
	}
	if !found || !client.Enabled || client.AuthMethod != mcpclient.AuthBearer {
		return mcpclient.Client{}, http.StatusUnauthorized
	}
	if err := gateway.clients.Touch(request.Context(), client.ID, gateway.now()); err != nil {
		slog.WarnContext(request.Context(), "could not record the use of an external mcp token", "client", client.Name, "error", err)
	}
	return client, http.StatusOK
}

// admit counts a request of the client, or reports false when it already sent RateLimit of them within RateWindow.
func (gateway *Gateway) admit(clientID int64) bool {
	gateway.mutex.Lock()
	defer gateway.mutex.Unlock()
	now := gateway.now()
	times := gateway.recent[clientID]
	for len(times) > 0 && now.Sub(times[0]) >= RateWindow {
		times = times[1:]
	}
	if len(times) >= RateLimit {
		gateway.recent[clientID] = times
		return false
	}
	gateway.recent[clientID] = append(times, now)
	return true
}
