package middleware

import (
	"log/slog"
	"net/http"

	"telebrain/domain/todosync"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

const syncOffMessage = "外部同步未開啟"

// RequireTodoSync answers 409 while the external todo sync is turned off, and 503 with unavailableMessage when the
// switch cannot be read; a nil feature reads as turned off.
func RequireTodoSync(feature todosync.FeatureSwitch, unavailableMessage string) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		enabled := false
		if feature != nil {
			var err error
			if enabled, err = feature.Enabled(ctx.Context()); err != nil {
				slog.ErrorContext(ctx.Context(), "could not read the todo sync switch", "error", err)
				return errorpkg.ErrServiceUnavailable.Err().WithMessage("%s", unavailableMessage)
			}
		}
		if !enabled {
			return errorpkg.ErrInvalidParameter.Err().WithStatus(http.StatusConflict).WithMessage(syncOffMessage)
		}
		return ctx.Next()
	}
}
