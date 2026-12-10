// Package errs is the transport-neutral error taxonomy shared by every layer.
//
// Domain and service code returns *errs.Error; the HTTP layer (package httpx)
// alone decides how to render it, so domain packages stay free of net/http
// while still expressing precisely why an action was refused.
//
// Every error carries a stable machine-readable Code (clients may branch on
// it) and a safe, human Message. Err holds the wrapped cause for logs only; it
// is never sent to clients.
package errs

import (
	"errors"
	"fmt"
	"time"
)

// Kind is the coarse category of a failure, mapped to a status by the HTTP layer.
type Kind uint8

const (
	KindInternal Kind = iota
	KindInvalid
	KindUnauthenticated
	KindForbidden
	KindNotFound
	KindConflict
	KindPrecondition // request understood but current state forbids it
	KindRateLimited
	KindUnavailable // a dependency (e.g. the orchestrator) is degraded
)

func (k Kind) String() string {
	switch k {
	case KindInvalid:
		return "invalid"
	case KindUnauthenticated:
		return "unauthenticated"
	case KindForbidden:
		return "forbidden"
	case KindNotFound:
		return "not_found"
	case KindConflict:
		return "conflict"
	case KindPrecondition:
		return "precondition_failed"
	case KindRateLimited:
		return "rate_limited"
	case KindUnavailable:
		return "unavailable"
	default:
		return "internal"
	}
}

// Error is a domain failure with enough context to render an actionable response.
type Error struct {
	Kind    Kind
	Code    string            // stable identifier, e.g. "registration_closed"
	Message string            // human-readable and actionable
	Fields  map[string]string // per-field validation problems, if any
	Err     error             // wrapped cause, never exposed to clients

	// RetryAfter, when positive, tells clients how long to wait before retrying
	// (rendered as a Retry-After header).
	RetryAfter time.Duration

	// Logged is set once the cause has been logged (with its correlation id), so
	// the HTTP layer does not log it a second time.
	Logged bool
}

// WithRetryAfter sets the retry hint and returns e for chaining.
func (e *Error) WithRetryAfter(d time.Duration) *Error {
	e.RetryAfter = d
	return e
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

// WithField attaches a field-level problem and returns e for chaining.
func (e *Error) WithField(name, problem string) *Error {
	if e.Fields == nil {
		e.Fields = make(map[string]string, 1)
	}
	e.Fields[name] = problem
	return e
}

// Wrap attaches a cause and returns e for chaining.
func (e *Error) Wrap(err error) *Error {
	e.Err = err
	return e
}

func newf(kind Kind, code, format string, a ...any) *Error {
	return &Error{Kind: kind, Code: code, Message: fmt.Sprintf(format, a...)}
}

// Constructors, one per kind. code is a stable snake_case identifier that
// clients may branch on; the message is for humans and may change.
func Internal(code, format string, a ...any) *Error {
	return newf(KindInternal, code, format, a...)
}
func Invalid(code, format string, a ...any) *Error {
	return newf(KindInvalid, code, format, a...)
}
func Unauthenticated(code, format string, a ...any) *Error {
	return newf(KindUnauthenticated, code, format, a...)
}
func Forbidden(code, format string, a ...any) *Error {
	return newf(KindForbidden, code, format, a...)
}
func NotFound(code, format string, a ...any) *Error {
	return newf(KindNotFound, code, format, a...)
}
func Conflict(code, format string, a ...any) *Error {
	return newf(KindConflict, code, format, a...)
}
func Precondition(code, format string, a ...any) *Error {
	return newf(KindPrecondition, code, format, a...)
}
func RateLimited(code, format string, a ...any) *Error {
	return newf(KindRateLimited, code, format, a...)
}
func Unavailable(code, format string, a ...any) *Error {
	return newf(KindUnavailable, code, format, a...)
}

// From extracts the *Error in err's chain, reporting whether one was found.
func From(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// KindOf reports the kind of err, defaulting to KindInternal for foreign errors.
func KindOf(err error) Kind {
	if e, ok := From(err); ok {
		return e.Kind
	}
	return KindInternal
}

// CodeOf reports the stable code of err, or "internal_error" for foreign errors.
func CodeOf(err error) string {
	if e, ok := From(err); ok {
		return e.Code
	}
	return "internal_error"
}
