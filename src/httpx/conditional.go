package httpx

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"
)

// WeakETag builds a weak entity tag from a row's updated_at and optional
// version counter: W/"<unix-nanos>-<version>". Pass version 0 when unused.
func WeakETag(updatedAt time.Time, version int64) string {
	return fmt.Sprintf(`W/"%d-%d"`, updatedAt.UnixNano(), version)
}

// etagMatches reports whether header (an If-Match / If-None-Match value)
// matches etag using weak comparison; "*" matches any existing representation.
func etagMatches(header, etag string) bool {
	if etag == "" {
		return false
	}
	header = strings.TrimSpace(header)
	if header == "*" {
		return true
	}
	norm := func(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "W/") }
	want := norm(etag)
	for _, c := range strings.Split(header, ",") {
		if norm(c) == want {
			return true
		}
	}
	return false
}

// CheckIfMatch enforces an optimistic-concurrency If-Match precondition. It
// returns nil when the header is empty or matches current, otherwise a 412
// problem (code precondition_failed). Comparison is weak, because the
// WeakETag form is what this package issues.
func CheckIfMatch(ctx context.Context, ifMatch, current string) error {
	if strings.TrimSpace(ifMatch) == "" || etagMatches(ifMatch, current) {
		return nil
	}
	return NewProblem(ctx, http.StatusPreconditionFailed, CodePrecondition,
		"The resource has changed since you last fetched it; reload and retry.")
}

// CheckIfNoneMatch implements conditional GET. It returns a 304 problem (no
// body is sent for 304) when ifNoneMatch matches current, otherwise nil.
func CheckIfNoneMatch(ctx context.Context, ifNoneMatch, current string) error {
	if strings.TrimSpace(ifNoneMatch) != "" && etagMatches(ifNoneMatch, current) {
		return NewProblem(ctx, http.StatusNotModified, CodeNotModified, "").WithHeader("ETag", current)
	}
	return nil
}

// Location returns the URL path of a created resource: base + "/" + id, with
// duplicate slashes cleaned. Use it for the Location header of a 201.
func Location(base, id string) string {
	if base == "" || id == "" {
		return ""
	}
	return path.Clean("/" + strings.Trim(base, "/") + "/" + escapeSegment(id))
}

func escapeSegment(s string) string {
	return strings.NewReplacer("/", "%2F", "?", "%3F", "#", "%23").Replace(s)
}
