package middleware

import (
	"errors"
	"log/slog"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

const generalErrorField = "general"

// ErrorHandler is the fiber.Config.ErrorHandler of the console server: every error a handler
// returns becomes {"ok":false,"errors":[{"field":"general","message":...}]} with the status of
// the error (a *errorpkg.Error or *fiber.Error), or 500 for any other error.
func ErrorHandler(ctx fiber.Ctx, err error) error {
	type fieldError struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	}
	type response struct {
		OK     bool         `json:"ok"`
		Errors []fieldError `json:"errors"`
	}

	status, message := describeError(err)
	if status >= fiber.StatusInternalServerError {
		slog.ErrorContext(ctx.Context(), "request failed", "error", err, "path", ctx.Path())
	}
	return ctx.Status(status).JSON(response{OK: false, Errors: []fieldError{{Field: generalErrorField, Message: message}}})
}

// describeError returns the HTTP status and the message to show for err.
func describeError(err error) (int, string) {
	var apiErr *errorpkg.Error
	if errors.As(err, &apiErr) {
		status := apiErr.StatusCode
		if status == 0 {
			status = fiber.StatusInternalServerError
		}
		if apiErr.Message != "" {
			return status, apiErr.Message
		}
		return status, apiErr.ErrorCode.String()
	}
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return fiberErr.Code, fiberErr.Message
	}
	return fiber.StatusInternalServerError, err.Error()
}
