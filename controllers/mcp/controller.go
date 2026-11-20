// Package mcp guards and serves the MCP endpoint.
package mcp

import (
	"crypto/subtle"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

const bearerPrefix = "Bearer "

// TokenProvider returns the bearer token the endpoint accepts; "" while the endpoint is not served.
type TokenProvider interface {
	MCPToken() string
}

// Controller serves /mcp behind the bearer token check.
type Controller struct {
	tokens  TokenProvider
	handler fiber.Handler
}

// NewController creates the controller around the MCP http handler.
func NewController(tokens TokenProvider, handler http.Handler) *Controller {
	return &Controller{tokens: tokens, handler: adaptor.HTTPHandler(handler)}
}

// Serve answers 404 while no token is configured, 403 to any request carrying an Origin header, 401 to a
// request without the exact bearer token, and hands every other request to the MCP handler.
func (controller *Controller) Serve(ctx fiber.Ctx) error {
	token := controller.tokens.MCPToken()
	if token == "" {
		return ctx.SendStatus(fiber.StatusNotFound)
	}
	if origin := ctx.Req().Get(fiber.HeaderOrigin); origin != "" {
		slog.WarnContext(ctx.Context(), "reject mcp request with origin", "origin", origin)
		return ctx.Status(fiber.StatusForbidden).SendString("不接受帶 Origin 的請求")
	}
	expected := bearerPrefix + token
	if subtle.ConstantTimeCompare([]byte(ctx.Req().Get(fiber.HeaderAuthorization)), []byte(expected)) != 1 {
		slog.WarnContext(ctx.Context(), "reject mcp request without the token", "path", ctx.Path())
		return ctx.Status(fiber.StatusUnauthorized).SendString("unauthorized")
	}
	return controller.handler(ctx)
}
