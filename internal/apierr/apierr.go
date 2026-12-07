// SPDX-License-Identifier: AGPL-3.0-or-later

// Package apierr defines the client-facing domain errors returned by services.
// The HTTP layer maps a Kind to a status code; Code is stable for i18n lookups
// and Message is a safe English fallback. Services never put internal detail
// into these errors.
package apierr

import "errors"

// Kind classifies a domain error.
type Kind int

// Error kinds and their HTTP status codes.
const (
	KindNotFound  Kind = iota // 404
	KindForbidden             // 403
	KindConflict              // 409
	KindInvalid               // 400
)

// Error is a safe, client-facing domain error.
type Error struct {
	Kind    Kind
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// NotFound is a missing (or deliberately hidden) resource.
func NotFound(code, message string) *Error { return &Error{KindNotFound, code, message} }

// Forbidden means the caller is known but lacks the role for the action.
func Forbidden(code, message string) *Error { return &Error{KindForbidden, code, message} }

// Conflict means the request conflicts with the current state.
func Conflict(code, message string) *Error { return &Error{KindConflict, code, message} }

// Invalid means the request is well-formed JSON but its values cannot be used.
func Invalid(code, message string) *Error { return &Error{KindInvalid, code, message} }

// Is reports whether err is an *Error with the given code.
func Is(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// ErrNotFound is the generic hidden-resource error.
func ErrNotFound() *Error {
	return NotFound("not_found", "The requested resource was not found.")
}
