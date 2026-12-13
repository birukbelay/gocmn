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

// StrongETag builds a strong entity tag from a row's updated_at and optional version counter:
// "<unix-nanos>-<version>". Use it when every write bumps updated_at (or version), so equal tags
// mean an identical representation; If-Match only accepts strong tags (RFC 9110 section 13.1.1).
func StrongETag(updatedAt time.Time, version int64) string {
	return fmt.Sprintf(`"%d-%d"`, updatedAt.UnixNano(), version)
}

// ParseETag reads back the updated_at and version of a tag built by StrongETag or WeakETag. ok is
// false for any other tag (a tag from another server, garbage).
func ParseETag(tag string) (updatedAt time.Time, version int64, ok bool) {
	tag = strings.TrimPrefix(strings.TrimSpace(tag), "W/")
	if len(tag) < 2 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		return time.Time{}, 0, false
	}
	var nanos int64
	if n, err := fmt.Sscanf(tag[1:len(tag)-1], "%d-%d", &nanos, &version); err != nil || n != 2 {
		return time.Time{}, 0, false
	}
	return time.Unix(0, nanos).UTC(), version, true
}

// strongMatches reports whether header (an If-Match value) matches etag using strong comparison:
// both tags must be strong and identical; "*" matches any existing representation.
func strongMatches(header, etag string) bool {
	etag = strings.TrimSpace(etag)
	if etag == "" || strings.HasPrefix(etag, "W/") {
		return false
	}
	header = strings.TrimSpace(header)
	if header == "*" {
		return true
	}
	for _, c := range strings.Split(header, ",") {
		if strings.TrimSpace(c) == etag {
			return true
		}
	}
	return false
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
// problem (code precondition_failed). Comparison is strong (RFC 9110 section
// 13.1.1): a weak tag (W/"...") never matches, so issue current with StrongETag.
// "*" matches any existing representation (current != "").
func CheckIfMatch(ctx context.Context, ifMatch, current string) error {
	if strings.TrimSpace(ifMatch) == "" || strongMatches(ifMatch, current) {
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
