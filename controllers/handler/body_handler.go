// Package handler wraps controller methods into fiber handlers.
package handler

import (
	"encoding/json"
	"fmt"
	"reflect"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

type options struct {
	unmarshalMessage string
}

// Option customizes BodyHandler.
type Option func(*options)

// WithUnmarshalMessage sets the text that prefixes the decoding error returned when the request body is invalid.
func WithUnmarshalMessage(message string) Option {
	return func(opts *options) { opts.unmarshalMessage = message }
}

// BodyHandler decodes the JSON request body into a T and passes it to handle. A body that cannot be
// decoded is returned as errorpkg.ErrUnmarshalBody. T must be a struct type; BodyHandler panics
// when it is created with any other type.
func BodyHandler[T any](handle func(fiber.Ctx, T) error, opts ...Option) fiber.Handler {
	if kind := reflect.TypeFor[T]().Kind(); kind != reflect.Struct {
		panic(fmt.Sprintf("BodyHandler only accepts struct type, got %s", reflect.TypeFor[T]()))
	}
	settings := options{unmarshalMessage: errorpkg.ErrUnmarshalBody.String()}
	for _, opt := range opts {
		opt(&settings)
	}

	return func(ctx fiber.Ctx) error {
		var body T
		if err := json.Unmarshal(ctx.Req().Body(), &body); err != nil {
			return errorpkg.ErrUnmarshalBody.Err().WithMessage("%s：%v", settings.unmarshalMessage, err)
		}
		return handle(ctx, body)
	}
}
