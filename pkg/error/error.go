package errorpkg

import (
	"fmt"
	"net/http"
	"strconv"
)

// Error is an API error: an HTTP status, a stable code and an optional message.
type Error struct {
	StatusCode int `json:"-"`
	ErrorCode  ErrorCode
	Message    string `json:",omitempty"`
	// cause is the internal failure behind the error; it is for the log and never part of a response.
	cause error
}

// New converts err into an *Error; nil yields a success value.
func New(err error) *Error {
	if err == nil {
		return &Error{StatusCode: http.StatusOK}
	}
	switch typed := err.(type) {
	case ErrorCode:
		return typed.Err()
	case *Error:
		copied := *typed
		return &copied
	case Error:
		return &typed
	}
	return &Error{StatusCode: http.StatusInternalServerError, ErrorCode: ErrUnknown, Message: err.Error()}
}

// Error implements error.
func (e Error) Error() string {
	message := ""
	if e.Message != "" {
		message = ", msg: " + e.Message
	}
	return "code: " + strconv.Itoa(int(e.ErrorCode)) + message
}

// IsNil reports whether e carries no failure.
func (e Error) IsNil() bool {
	return e.Message == "" && e.ErrorCode == 0 && (e.StatusCode == 0 || e.StatusCode == http.StatusOK)
}

// Is matches an ErrorCode, *Error or Error by code.
func (e Error) Is(target error) bool {
	switch typed := target.(type) {
	case ErrorCode:
		return e.ErrorCode == typed
	case *Error:
		return e.ErrorCode == typed.ErrorCode
	case Error:
		return e.ErrorCode == typed.ErrorCode
	}
	return false
}

// Unwrap returns the internal cause set by WithCause.
func (e Error) Unwrap() error { return e.cause }

// WithCause records the internal failure behind the error without changing the message the client sees.
func (e *Error) WithCause(err error) *Error {
	e.cause = err
	return e
}

// WithError sets the message from err; use it only for an err whose text is meant for the client.
func (e *Error) WithError(err error) *Error {
	e.Message = err.Error()
	return e
}

// WithMessage appends a formatted message.
func (e *Error) WithMessage(format string, arguments ...any) *Error {
	text := format
	if len(arguments) > 0 {
		text = fmt.Sprintf(format, arguments...)
	}
	if e.Message != "" {
		e.Message += ";"
	}
	e.Message += text
	return e
}

// WithStatus sets the HTTP status code.
func (e *Error) WithStatus(status int) *Error {
	e.StatusCode = status
	return e
}
