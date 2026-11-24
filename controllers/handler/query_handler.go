package handler

import (
	"fmt"
	"reflect"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// QueryHandler binds the query string into Q, runs handle, and writes the response as JSON with
// status 200. Q must be a struct type; QueryHandler panics when it is created with any other type.
// A query that cannot be bound is returned as errorpkg.ErrInvalidParameter.
func QueryHandler[Q, R any](handle func(*QueryRequest[Q]) (R, error)) fiber.Handler {
	if kind := reflect.TypeFor[Q]().Kind(); kind != reflect.Struct {
		panic(fmt.Sprintf("QueryHandler only accepts struct type, got %s", reflect.TypeFor[Q]()))
	}

	return func(ctx fiber.Ctx) error {
		request := &QueryRequest[Q]{Ctx: ctx}
		if err := ctx.Bind().Query(&request.Query); err != nil {
			return errorpkg.ErrInvalidParameter.Err().WithError(err)
		}
		response, err := handle(request)
		if err != nil {
			return err
		}
		return ctx.JSON(response)
	}
}
