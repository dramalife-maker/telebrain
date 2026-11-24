package handler

import "github.com/gofiber/fiber/v3"

// EmptyHandler runs handle, which writes its own response, for a request without a decoded query or body. An error is
// returned to the server's error handler.
func EmptyHandler(handle func(*EmptyRequest) error) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		return handle(&EmptyRequest{Ctx: ctx})
	}
}
