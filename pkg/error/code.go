// Package errorpkg defines typed errors carrying an HTTP status and a stable code.
package errorpkg

import "net/http"

//go:generate stringer -type=ErrorCode -linecomment

// ErrorCode identifies a failure class; the numeric value is part of the API.
type ErrorCode int

// Generic errors (1000 ~ 1099).
const (
	ErrUnknown            ErrorCode = iota + 1000 // unknown error
	ErrNotFound                                   // resource not found
	ErrServiceUnavailable                         // service unavailable
)

// Request errors (4100 ~ 4199).
const (
	ErrUnmarshalBody    ErrorCode = iota + 4100 // unmarshal body failed
	ErrInvalidParameter                         // invalid parameter
	ErrForbiddenHost                            // loopback host required
	ErrCrossOrigin                              // cross-origin request rejected
)

// Settings errors (4200 ~ 4299).
const (
	ErrSettingsValidation ErrorCode = iota + 4200 // settings validation failed
	ErrApplyFailed                                // apply settings failed
)

// Err returns the Error for the code with its default HTTP status.
func (code ErrorCode) Err() *Error {
	return &Error{StatusCode: code.defaultStatus(), ErrorCode: code}
}

// Error lets an ErrorCode be returned as an error value.
func (code ErrorCode) Error() string { return code.String() }

func (code ErrorCode) defaultStatus() int {
	switch code {
	case ErrNotFound:
		return http.StatusNotFound
	case ErrUnmarshalBody, ErrInvalidParameter, ErrSettingsValidation:
		return http.StatusBadRequest
	case ErrForbiddenHost, ErrCrossOrigin:
		return http.StatusForbidden
	case ErrServiceUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
