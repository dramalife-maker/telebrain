package middleware

import (
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// RequireRunning answers 503 with message while the process is not in running mode, so a route that reads
// or writes data never runs in setup mode.
func RequireRunning(provider runtimedomain.StatusProvider, message string) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		if provider.Snapshot().Mode != entity.ModeRunning {
			return errorpkg.ErrServiceUnavailable.Err().WithMessage("%s", message)
		}
		return ctx.Next()
	}
}
