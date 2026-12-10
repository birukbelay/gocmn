package httpx

import (
	"errors"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
)

var hooksOnce sync.Once

// InstallHooks makes every error huma itself produces (validation, 404/405,
// handler errors) a Problem. It is idempotent and process-global; it is safe to
// call from several places.
func InstallHooks() {
	hooksOnce.Do(func() {
		huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
			return NewError(status, msg, errs...)
		}
		huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
			if ctx == nil {
				return NewError(status, msg, errs...)
			}
			p := newError(ctx.Context(), status, msg, errs...)
			enrich(ctx, p)
			return p
		}
	})
}

// Configure installs the hooks and a response transformer that stamps every
// Problem with the request's correlation id and instance. Call it on the
// huma.Config before creating the API.
func Configure(cfg *huma.Config) {
	InstallHooks()
	cfg.Transformers = append(cfg.Transformers, func(ctx huma.Context, _ string, v any) (any, error) {
		var p *Problem
		if errors.As(asError(v), &p) {
			enrich(ctx, p)
		}
		return v, nil
	})
}

func asError(v any) error {
	e, _ := v.(error)
	return e
}

// enrich adds the request-scoped fields of a problem and copies its headers
// (Retry-After, ETag) onto the response: huma only does that itself for errors
// a handler returns directly.
func enrich(ctx huma.Context, p *Problem) {
	for k, vs := range p.headers {
		if len(vs) > 0 {
			ctx.SetHeader(k, vs[0])
		}
	}
	if p.CorrelationID == "" {
		p.CorrelationID = CorrelationID(ctx.Context())
	}
	if p.Instance == "" {
		if u := ctx.URL(); u.Path != "" {
			p.Instance = u.Path
		}
	}
}

// fieldName turns huma's "body.name" / "path.id" / "query.limit" into the bare
// field name.
func fieldName(loc string) string {
	for _, pfx := range []string{"body.", "path.", "query.", "header.", "cookie."} {
		if strings.HasPrefix(loc, pfx) {
			return strings.TrimPrefix(loc, pfx)
		}
	}
	if loc == "body" {
		return ""
	}
	return loc
}
