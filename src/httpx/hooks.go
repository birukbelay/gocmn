package httpx

import (
	"errors"
	"maps"
	"net/http"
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
//
// It also accepts JSON Merge Patch bodies (RFC 7396): requests sent as
// application/merge-patch+json are decoded as JSON, and every PATCH operation
// documents that media type next to application/json.
func Configure(cfg *huma.Config) {
	InstallHooks()
	acceptMergePatch(cfg)
	cfg.Transformers = append(cfg.Transformers, func(ctx huma.Context, _ string, v any) (any, error) {
		var p *Problem
		if errors.As(asError(v), &p) {
			enrich(ctx, p)
		}
		return v, nil
	})
}

// MergePatchContentType is the JSON Merge Patch media type (RFC 7396).
const MergePatchContentType = "application/merge-patch+json"

// acceptMergePatch registers the merge-patch media type as a JSON format and documents it on PATCH
// operations. The format map is copied first: huma.DefaultConfig shares huma.DefaultFormats.
func acceptMergePatch(cfg *huma.Config) {
	// Step 1: decode application/merge-patch+json like application/json (unknown types answer 415)
	formats := maps.Clone(cfg.Formats)
	if formats == nil {
		formats = map[string]huma.Format{}
	}
	if _, ok := formats[MergePatchContentType]; !ok {
		formats[MergePatchContentType] = huma.DefaultJSONFormat
	}
	cfg.Formats = formats
	// Step 2: document it on every PATCH operation that takes a JSON body (same schema)
	if cfg.OpenAPI == nil {
		return
	}
	cfg.OpenAPI.OnAddOperation = append(cfg.OpenAPI.OnAddOperation, func(_ *huma.OpenAPI, op *huma.Operation) {
		if op.Method != http.MethodPatch || op.RequestBody == nil || op.RequestBody.Content == nil {
			return
		}
		jsonBody, ok := op.RequestBody.Content["application/json"]
		if !ok {
			return
		}
		if _, exists := op.RequestBody.Content[MergePatchContentType]; !exists {
			op.RequestBody.Content[MergePatchContentType] = jsonBody
		}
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
	// a problem built before SetProblemTypeBase (or by hand) still gets its type URI
	if p.Type == "" || p.Type == "about:blank" {
		p.Type = ProblemType(p.Code)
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
