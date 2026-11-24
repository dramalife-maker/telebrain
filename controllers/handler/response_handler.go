package handler

import "github.com/gofiber/fiber/v3"

// ResponseHandler runs handle and writes its response as JSON with status 200. An error is returned
// to the server's error handler and nothing is written.
func ResponseHandler[R any](handle func(*EmptyRequest) (R, error)) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		response, err := handle(&EmptyRequest{Ctx: ctx})
		if err != nil {
			return err
		}
		return ctx.JSON(response)
	}
}
