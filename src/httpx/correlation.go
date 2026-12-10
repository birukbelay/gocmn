package httpx

import (
	"context"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/oklog/ulid/v2"
)

// RequestIDHeader is the header carrying the correlation id both ways. It is
// the same header the server's request-id middleware uses.
const RequestIDHeader = "X-Request-ID"

// requestIDLocalsKey is the fiber Locals key the server's request-id
// middleware stores the id under (server.RequestIDKey).
const requestIDLocalsKey = "requestid"

var requestIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type ctxKey struct{}

// WithCorrelationID returns ctx carrying id.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// CorrelationID returns the correlation id on ctx, or "". A nil ctx is allowed.
func CorrelationID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// Correlate is a huma middleware that establishes the correlation id: the one
// the server's request-id middleware already set, else a sane incoming
// X-Request-ID, else a new ULID. It stores it on the request context and
// echoes it in the X-Request-ID response header.
func Correlate() func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		id := CorrelationID(ctx.Context())
		if id == "" {
			if v, ok := ctx.Context().Value(requestIDLocalsKey).(string); ok && requestIDRe.MatchString(v) {
				id = v
			}
		}
		if id == "" {
			if h := strings.TrimSpace(ctx.Header(RequestIDHeader)); requestIDRe.MatchString(h) {
				id = h
			}
		}
		if id == "" {
			id = ulid.Make().String()
		}
		ctx.SetHeader(RequestIDHeader, id)
		next(huma.WithContext(ctx, WithCorrelationID(ctx.Context(), id)))
	}
}

// LogError logs an internal failure with its correlation id. The cause text
// stays in the log; it is never sent to the client.
func LogError(ctx context.Context, msg string, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	slog.ErrorContext(ctx, msg, "error", err, "correlation_id", CorrelationID(ctx))
}

func sortFieldErrors(f []FieldError) {
	sort.Slice(f, func(i, j int) bool { return f[i].Field < f[j].Field })
}
