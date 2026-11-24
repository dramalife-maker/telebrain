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

// BodyHandler decodes the JSON request body into B and passes a BodyRequest to handle. A body that
// cannot be decoded is returned as errorpkg.ErrUnmarshalBody. B must be a struct type; BodyHandler
// panics when it is created with any other type.
func BodyHandler[B any](handle func(*BodyRequest[B]) error, opts ...Option) fiber.Handler {
	if kind := reflect.TypeFor[B]().Kind(); kind != reflect.Struct {
		panic(fmt.Sprintf("BodyHandler only accepts struct type, got %s", reflect.TypeFor[B]()))
	}
	settings := options{unmarshalMessage: errorpkg.ErrUnmarshalBody.String()}
	for _, opt := range opts {
		opt(&settings)
	}

	return func(ctx fiber.Ctx) error {
		request := &BodyRequest[B]{Ctx: ctx}
		if err := json.Unmarshal(ctx.Req().Body(), &request.Body); err != nil {
			return errorpkg.ErrUnmarshalBody.Err().WithMessage("%s：%v", settings.unmarshalMessage, err)
		}
		return handle(request)
	}
}
