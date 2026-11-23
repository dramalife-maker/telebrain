// Package mcp guards and serves the MCP endpoint.
package mcp

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

const bearerPrefix = "Bearer "

// TokenProvider returns the bearer token the endpoint accepts; "" while the endpoint is not served.
type TokenProvider interface {
	MCPToken() string
}

// RunTokens knows the tokens of the short-lived agent runs in progress.
type RunTokens interface {
	Known(token string) bool
}

// Controller serves /mcp behind the bearer token check.
type Controller struct {
	tokens  TokenProvider
	runs    RunTokens
	handler fiber.Handler
}

// NewController creates the controller around the MCP http handler; runs may be nil, then only the token of the settings is accepted.
func NewController(tokens TokenProvider, runs RunTokens, handler http.Handler) *Controller {
	return &Controller{tokens: tokens, runs: runs, handler: adaptor.HTTPHandler(handler)}
}

// Serve answers 404 while no token is configured, 403 to any request carrying an Origin header, 401 to a
// request without the exact bearer token or the token of a run in progress, and hands every other request to the MCP handler.
func (controller *Controller) Serve(ctx fiber.Ctx) error {
	token := controller.tokens.MCPToken()
	if token == "" {
		return ctx.SendStatus(fiber.StatusNotFound)
	}
	if origin := ctx.Req().Get(fiber.HeaderOrigin); origin != "" {
		slog.WarnContext(ctx.Context(), "reject mcp request with origin", "origin", origin)
		return ctx.Status(fiber.StatusForbidden).SendString("不接受帶 Origin 的請求")
	}
	presented := ctx.Req().Get(fiber.HeaderAuthorization)
	if subtle.ConstantTimeCompare([]byte(presented), []byte(bearerPrefix+token)) != 1 && !controller.isRun(presented) {
		slog.WarnContext(ctx.Context(), "reject mcp request without the token", "path", ctx.Path())
		return ctx.Status(fiber.StatusUnauthorized).SendString("unauthorized")
	}
	return controller.handler(ctx)
}

// isRun reports whether the Authorization header carries the token of a run in progress.
func (controller *Controller) isRun(header string) bool {
	candidate, isBearer := strings.CutPrefix(header, bearerPrefix)
	return isBearer && controller.runs != nil && controller.runs.Known(candidate)
}
