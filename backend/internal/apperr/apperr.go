// Package apperr defines the errors that cross layer boundaries.
//
// The store and service layers return these; the HTTP layer turns the Kind
// into a status code. Any other error is treated as an internal failure: it
// is logged and the client only sees a generic message.
package apperr

import "errors"

type Kind int

const (
	KindInvalid      Kind = iota + 1 // 400: the request itself is wrong
	KindUnauthorized                 // 401: not logged in, or bad credentials
	KindForbidden                    // 403: logged in, but not allowed
	KindNotFound                     // 404
	KindConflict                     // 409
	KindTooLarge                     // 413
)

type Error struct {
	Kind    Kind
	Code    string // stable machine-readable code, e.g. "email_taken"
	Message string // safe to show to the user
}

func (e *Error) Error() string { return e.Message }

func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

func Invalid(message string) *Error { return New(KindInvalid, "invalid_request", message) }

var (
	// NotFound is also returned when something exists but belongs to another
	// user, so a caller cannot find out which ids are real.
	NotFound     = New(KindNotFound, "not_found", "Not found")
	Unauthorized = New(KindUnauthorized, "unauthorized", "Authentication required")
	Forbidden    = New(KindForbidden, "forbidden", "You do not have access to this")
)

// As returns the *Error inside err, if there is one.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
