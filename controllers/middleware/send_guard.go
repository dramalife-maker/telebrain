package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log/slog"

	"github.com/gofiber/fiber/v3"
)

// SendTokenHeader carries the per-launch token of the console page.
const SendTokenHeader = "X-Telebrain-Send-Token"

// SendTokenRefused is the answer to a request that does not come from the console page.
const SendTokenRefused = "這個請求不是從控制台頁面送出的"

// NewSendToken draws the token of one launch: 32 random bytes in hex.
func NewSendToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("draw the send token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// RequireSendToken admits a request only when its Origin is exactly the console origin (http://<Host>) and its
// X-Telebrain-Send-Token equals token; a missing Origin is refused. An empty token admits nothing.
func RequireSendToken(token string) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		host := string(ctx.RequestCtx().Request.Header.Host())
		origin := ctx.Req().Get(fiber.HeaderOrigin)
		given := ctx.Req().Get(SendTokenHeader)
		if token == "" || origin == "" || origin != "http://"+host || subtle.ConstantTimeCompare([]byte(given), []byte(token)) != 1 {
			slog.WarnContext(ctx.Context(), "refused a send request that is not from the console page", "has_origin", origin != "", "has_token", given != "")
			return ctx.Status(fiber.StatusForbidden).JSON(fiber.Map{"ok": false, "error": SendTokenRefused})
		}
		return ctx.Next()
	}
}
