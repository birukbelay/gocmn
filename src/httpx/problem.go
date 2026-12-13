// Package httpx is the shared HTTP error and API-shape toolkit on top of huma.
//
// Errors are RFC 9457 problem details (application/problem+json) with a stable
// machine `code`, the request's `correlation_id` and, for validation failures,
// an `errors` array. Internal error text is never sent to clients.
//
// Wire it once per API:
//
//	cfg := huma.DefaultConfig("API", "1.0.0")
//	httpx.Configure(&cfg)                    // problem errors + instance/correlation
//	api := humafiber.New(app, cfg)
//	api.UseMiddleware(httpx.Correlate())     // X-Request-ID / correlation id
//
// gocmn's server.CreateFiber and server.Create do this for you.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/birukbelay/gocmn/src/errs"
	"github.com/birukbelay/gocmn/src/pgerr"
)

// ProblemContentType is the media type every error is sent with.
const ProblemContentType = "application/problem+json"

// Problem is an RFC 9457 problem detail extended with a stable machine code, the
// correlation id and per-field validation problems. It is a huma.StatusError.
type Problem struct {
	Type          string       `json:"type" doc:"URI reference identifying the problem type; about:blank when the status says it all"`
	Title         string       `json:"title" doc:"Short, human-readable summary"`
	Status        int          `json:"status" doc:"HTTP status code"`
	Detail        string       `json:"detail,omitempty" doc:"Human-readable explanation of this occurrence"`
	Instance      string       `json:"instance,omitempty" doc:"URI reference of this occurrence (the request path)"`
	Code          string       `json:"code" doc:"Stable machine-readable error code"`
	CorrelationID string       `json:"correlation_id,omitempty" doc:"Request correlation id; quote it in support requests"`
	Errors        []FieldError `json:"errors,omitempty" doc:"Per-field validation problems"`

	headers http.Header
}

// FieldError is one validation problem.
type FieldError struct {
	Field    string `json:"field,omitempty"`
	Location string `json:"location,omitempty"`
	Message  string `json:"message"`
}

var (
	_ huma.StatusError       = (*Problem)(nil)
	_ huma.HeadersError      = (*Problem)(nil)
	_ huma.ContentTypeFilter = (*Problem)(nil)
)

func (p *Problem) Error() string {
	if p.Detail != "" {
		return p.Code + ": " + p.Detail
	}
	return p.Code
}

// GetStatus implements huma.StatusError.
func (p *Problem) GetStatus() int { return p.Status }

// ContentType implements huma.ContentTypeFilter.
func (p *Problem) ContentType(string) string { return ProblemContentType }

// GetHeaders implements huma.HeadersError.
func (p *Problem) GetHeaders() http.Header { return p.headers }

// WithHeader sets a response header carried with the problem.
func (p *Problem) WithHeader(key, value string) *Problem {
	if p.headers == nil {
		p.headers = http.Header{}
	}
	p.headers.Set(key, value)
	return p
}

// WithRetryAfter sets Retry-After in whole seconds (at least 1).
func (p *Problem) WithRetryAfter(d time.Duration) *Problem {
	return p.WithHeader("Retry-After", RetryAfter(d))
}

// RetryAfter formats d as a Retry-After delay-seconds value (at least 1).
func RetryAfter(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	if s < 1 {
		s = 1
	}
	return strconv.Itoa(s)
}

// problemTypeBase is the URI prefix of problem types (see SetProblemTypeBase); nil or "" means about:blank.
var problemTypeBase atomic.Pointer[string]

// SetProblemTypeBase makes every problem's `type` a URI per code (RFC 9457 section 3.1.1):
// base + code, e.g. SetProblemTypeBase("https://api.example.com/problems/") gives
// "https://api.example.com/problems/not_found". Point it at pages that document each code.
// An empty base restores the default "about:blank". Process-wide; call it once at startup.
func SetProblemTypeBase(base string) {
	base = strings.TrimSpace(base)
	problemTypeBase.Store(&base)
}

// ProblemType returns the `type` URI of code: base + code when SetProblemTypeBase was given a
// base, else "about:blank".
func ProblemType(code string) string {
	if b := problemTypeBase.Load(); b != nil && *b != "" && code != "" {
		return *b + code
	}
	return "about:blank"
}

// NewProblem builds a problem with an explicit status. An empty code is derived
// from the status.
func NewProblem(ctx context.Context, status int, code, detail string) *Problem {
	if code == "" {
		code = CodeForStatus(status)
	}
	return &Problem{
		Type: ProblemType(code), Title: http.StatusText(status), Status: status,
		Detail: detail, Code: code, CorrelationID: CorrelationID(ctx),
	}
}

// Stable codes for transport-level failures.
const (
	CodeBadRequest       = "bad_request"
	CodeUnauthenticated  = "auth.unauthenticated"
	CodeForbidden        = "auth.forbidden"
	CodeTokenRevoked     = "auth.token_revoked"
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeConflict         = "conflict"
	CodePrecondition     = "precondition_failed"
	CodeTooLarge         = "payload_too_large"
	CodeUnsupportedMedia = "unsupported_media_type"
	CodeValidation       = "validation_failed"
	CodeRateLimited      = "rate_limited"
	CodeInternal         = "internal_error"
	CodeUnavailable      = "unavailable"
	CodeNotModified      = "not_modified"
)

// CodeForStatus is the code a problem gets when nothing more specific is known.
func CodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return CodeBadRequest
	case http.StatusUnauthorized:
		return CodeUnauthenticated
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusMethodNotAllowed:
		return CodeMethodNotAllowed
	case http.StatusConflict:
		return CodeConflict
	case http.StatusPreconditionFailed:
		return CodePrecondition
	case http.StatusRequestEntityTooLarge:
		return CodeTooLarge
	case http.StatusUnsupportedMediaType:
		return CodeUnsupportedMedia
	case http.StatusUnprocessableEntity:
		return CodeValidation
	case http.StatusTooManyRequests:
		return CodeRateLimited
	case http.StatusNotModified:
		return CodeNotModified
	case http.StatusServiceUnavailable:
		return CodeUnavailable
	}
	if status >= 500 {
		return CodeInternal
	}
	return fmt.Sprintf("http_%d", status)
}

// StatusFor maps an errs.Kind to its HTTP status.
func StatusFor(k errs.Kind) int {
	switch k {
	case errs.KindInvalid:
		return http.StatusBadRequest
	case errs.KindUnauthenticated:
		return http.StatusUnauthorized
	case errs.KindForbidden:
		return http.StatusForbidden
	case errs.KindNotFound:
		return http.StatusNotFound
	case errs.KindConflict:
		return http.StatusConflict
	case errs.KindPrecondition:
		return http.StatusUnprocessableEntity
	case errs.KindRateLimited:
		return http.StatusTooManyRequests
	case errs.KindUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// genericDetail is the only text a client sees for a 5xx.
const genericDetail = "An unexpected error occurred. Quote the correlation id when reporting this."

// FromErr maps err onto a problem. A *Problem passes through; an *errs.Error
// (or a recognised database error, see pgerr.Translate) keeps its kind, code,
// safe message and fields; anything else is a logged 500 whose detail leaks
// nothing. Internal causes are logged with the correlation id.
func FromErr(ctx context.Context, err error) *Problem {
	if err == nil {
		return nil
	}
	var p *Problem
	if errors.As(err, &p) {
		if p.CorrelationID == "" {
			p.CorrelationID = CorrelationID(ctx)
		}
		return p
	}
	e, ok := errs.From(err)
	if !ok {
		e = pgerr.Translate(err)
	}
	if e == nil {
		e = errs.Internal(CodeInternal, "%s", genericDetail).Wrap(err)
	}
	return fromDomain(ctx, e)
}

func fromDomain(ctx context.Context, e *errs.Error) *Problem {
	status := StatusFor(e.Kind)
	p := NewProblem(ctx, status, e.Code, e.Message)
	for name, msg := range e.Fields {
		p.Errors = append(p.Errors, FieldError{Field: name, Message: msg})
	}
	sortFieldErrors(p.Errors)
	if e.RetryAfter > 0 {
		p.WithRetryAfter(e.RetryAfter)
	}
	if status >= 500 {
		p.Detail = genericDetail
		if e.Kind == errs.KindUnavailable && e.Message != "" {
			p.Detail = e.Message
		}
		if !e.Logged {
			LogError(ctx, "request failed", e)
		}
	}
	return p
}

// Err is FromErr typed as error, for handler returns. A nil err stays nil.
func Err(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	return FromErr(ctx, err)
}

// NewError builds the problem for huma.NewError semantics (status, message,
// causes) without a request context. Causes that are *errs.Error or database
// errors set the code; huma validation details become errors[]; for 5xx no
// cause text is exposed. Use it when you have no ctx (dtos does).
func NewError(status int, msg string, causes ...error) *Problem {
	return newError(nil, status, msg, causes...)
}

func newError(ctx context.Context, status int, msg string, causes ...error) *Problem {
	for _, c := range causes {
		if c == nil {
			continue
		}
		if e, ok := errs.From(c); ok {
			return fromDomain(ctx, e)
		}
		if status >= http.StatusInternalServerError {
			if e := pgerr.Translate(c); e != nil {
				return fromDomain(ctx, e)
			}
		}
	}
	p := NewProblem(ctx, status, "", msg)
	if status >= http.StatusInternalServerError {
		p.Detail = genericDetail
		for _, c := range causes {
			if c != nil {
				LogError(ctx, "request failed", c)
			}
		}
		return p
	}
	for _, c := range causes {
		var d huma.ErrorDetailer
		switch {
		case c == nil:
		case errors.As(c, &d):
			ed := d.ErrorDetail()
			p.Errors = append(p.Errors, FieldError{Field: fieldName(ed.Location), Location: ed.Location, Message: ed.Message})
		default:
			p.Errors = append(p.Errors, FieldError{Message: c.Error()})
		}
	}
	if status == http.StatusUnprocessableEntity && len(p.Errors) > 0 && p.Detail == "validation failed" {
		p.Detail = "The request is not valid; see errors."
	}
	return p
}

// WriteProblem writes p directly, for middlewares that refuse a request before
// any handler runs.
func WriteProblem(ctx huma.Context, p *Problem) {
	enrich(ctx, p)
	ctx.SetHeader("Content-Type", ProblemContentType)
	ctx.SetStatus(p.Status)
	_ = json.NewEncoder(ctx.BodyWriter()).Encode(p)
}

// WriteErr maps err with FromErr and writes it.
func WriteErr(ctx huma.Context, err error) { WriteProblem(ctx, FromErr(ctx.Context(), err)) }
