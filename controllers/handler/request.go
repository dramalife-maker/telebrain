package handler

import "github.com/gofiber/fiber/v3"

// Request carries the Fiber context plus the decoded query and body for a handler.
type Request[TQuery, TBody any] struct {
	Ctx   fiber.Ctx
	Query TQuery
	Body  TBody
}

type (
	// EmptyRequest is a request with no query or body fields.
	EmptyRequest = Request[struct{}, struct{}]
	// QueryRequest is a request whose query string binds into T.
	QueryRequest[T any] = Request[T, struct{}]
	// BodyRequest is a request whose JSON body binds into T.
	BodyRequest[T any] = Request[struct{}, T]
)
