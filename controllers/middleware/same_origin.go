// Package middleware holds the HTTP middleware shared by every route.
package middleware

import (
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// SameOrigin rejects a request unless its Host is a loopback name (127.0.0.1,
// localhost or [::1], any port, any letter case) and, when an Origin header is
// present, the Origin authority equals the Host. A missing Host is rejected.
func SameOrigin(ctx fiber.Ctx) error {
	host := string(ctx.RequestCtx().Request.Header.Host())
	if !isLoopbackHost(host) {
		slog.WarnContext(ctx.Context(), "reject request with non-loopback host", "host", host)
		return ctx.Status(fiber.StatusForbidden).SendString("loopback host required")
	}
	if origin := ctx.Req().Get(fiber.HeaderOrigin); origin != "" {
		authority := strings.TrimPrefix(strings.TrimPrefix(origin, "http://"), "https://")
		if authority != host {
			slog.WarnContext(ctx.Context(), "reject cross-origin request", "origin", origin, "host", host)
			return ctx.Status(fiber.StatusForbidden).SendString("cross-origin request rejected")
		}
	}
	return ctx.Next()
}

func isLoopbackHost(host string) bool {
	name, isValid := splitHostName(strings.TrimSpace(host))
	if !isValid {
		return false
	}
	return strings.EqualFold(name, "127.0.0.1") || strings.EqualFold(name, "localhost") || strings.EqualFold(name, "[::1]")
}

// splitHostName returns the host name without its optional port.
func splitHostName(host string) (string, bool) {
	if host == "" {
		return "", false
	}
	if strings.HasPrefix(host, "[") {
		end := strings.Index(host, "]")
		if end < 0 {
			return "", false
		}
		name, rest := host[:end+1], host[end+1:]
		if rest == "" {
			return name, true
		}
		port, hasColon := strings.CutPrefix(rest, ":")
		return name, hasColon && isPort(port)
	}
	name, port, hasPort := strings.Cut(host, ":")
	if !hasPort {
		return name, true
	}
	if strings.Contains(port, ":") {
		// Rust 版以最後一個冒號切分；多個冒號的非括號 IPv6 不是 loopback 名稱。
		lastColon := strings.LastIndex(host, ":")
		return host[:lastColon], isPort(host[lastColon+1:])
	}
	return name, isPort(port)
}

func isPort(value string) bool {
	if value == "" {
		return false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}
