package httpx

import (
	"fmt"
	"net/url"
	"strings"
)

// List is the offset-paginated list envelope.
type List[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

// NewList builds a List; a nil items slice becomes an empty one (JSON [] not null).
func NewList[T any](items []T, total int64, limit, offset int) List[T] {
	if items == nil {
		items = []T{}
	}
	return List[T]{Items: items, Total: total, Limit: limit, Offset: offset}
}

// LinkHeader builds an RFC 8288 Link header value (rel first, prev, next, last)
// for offset pagination. self is the request URL; its limit and offset query
// parameters are replaced. Only the relations that exist are emitted: no prev
// on the first page, no next on the last. It returns "" when limit <= 0.
func LinkHeader(self *url.URL, total int64, limit, offset int) string {
	if limit <= 0 || self == nil {
		return ""
	}
	if offset < 0 {
		offset = 0
	}
	link := func(off int, rel string) string {
		u := *self
		q := u.Query()
		q.Set("limit", fmt.Sprint(limit))
		q.Set("offset", fmt.Sprint(off))
		u.RawQuery = q.Encode()
		return fmt.Sprintf("<%s>; rel=%q", u.RequestURI(), rel)
	}
	lastOff := 0
	if total > 0 {
		lastOff = int((total-1)/int64(limit)) * limit
	}
	parts := []string{link(0, "first")}
	if offset > 0 {
		prev := offset - limit
		if prev < 0 {
			prev = 0
		}
		parts = append(parts, link(prev, "prev"))
	}
	if int64(offset+limit) < total {
		parts = append(parts, link(offset+limit, "next"))
	}
	parts = append(parts, link(lastOff, "last"))
	return strings.Join(parts, ", ")
}
