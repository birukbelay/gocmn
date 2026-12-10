// Package ratelimit provides an opt-in fixed-window rate limiter with an
// in-memory store and middleware for net/http, huma and fiber. Nothing is
// enabled unless you wire it in.
package ratelimit

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"
)

// Store counts hits per key inside a window. Implement it to back the limiter
// with Redis or another shared store.
type Store interface {
	// Hit records one request for key and returns the count in the current
	// window and when that window ends.
	Hit(ctx context.Context, key string, window time.Duration) (count int, resetAt time.Time, err error)
}

// Config configures a Limiter.
type Config struct {
	Limit  int           // max requests per window (default 60)
	Window time.Duration // window length (default 1m)
	Store  Store         // default: in-memory
	// FailOpen lets requests through when the Store errors. Default false
	// (fail closed, answering 429).
	FailOpen bool
	Now      func() time.Time // for tests
}

// Result is the outcome of one Allow call.
type Result struct {
	Allowed    bool
	Limit      int
	Remaining  int
	ResetAfter time.Duration // time until the window resets
}

// RetryAfterSeconds is ResetAfter rounded up to whole seconds (min 1).
func (r Result) RetryAfterSeconds() int {
	s := int((r.ResetAfter + time.Second - 1) / time.Second)
	if s < 1 {
		s = 1
	}
	return s
}

// Limiter is a fixed-window rate limiter.
type Limiter struct {
	cfg Config
}

// New builds a Limiter, applying defaults.
func New(cfg Config) *Limiter {
	if cfg.Limit <= 0 {
		cfg.Limit = 60
	}
	if cfg.Window <= 0 {
		cfg.Window = time.Minute
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Store == nil {
		cfg.Store = NewMemoryStore(cfg.Now)
	}
	return &Limiter{cfg: cfg}
}

// Allow counts a request for key.
func (l *Limiter) Allow(ctx context.Context, key string) Result {
	count, resetAt, err := l.cfg.Store.Hit(ctx, key, l.cfg.Window)
	res := Result{Limit: l.cfg.Limit}
	if err != nil {
		res.Allowed = l.cfg.FailOpen
		res.Remaining = 0
		res.ResetAfter = l.cfg.Window
		return res
	}
	res.ResetAfter = resetAt.Sub(l.cfg.Now())
	if res.ResetAfter < 0 {
		res.ResetAfter = 0
	}
	res.Remaining = max(l.cfg.Limit-count, 0)
	res.Allowed = count <= l.cfg.Limit
	return res
}

// headers returns the header values to set for a result.
func (r Result) headers() map[string]string {
	h := map[string]string{
		"RateLimit-Limit":     strconv.Itoa(r.Limit),
		"RateLimit-Remaining": strconv.Itoa(r.Remaining),
		"RateLimit-Reset":     strconv.Itoa(r.RetryAfterSeconds()),
	}
	if !r.Allowed {
		// RFC 9110 section 10.2.3: delay in seconds
		h["Retry-After"] = strconv.Itoa(r.RetryAfterSeconds())
	}
	return h
}

// KeyFunc derives the limiting key (e.g. client IP, user id) from a request.
type KeyFunc func(r *http.Request) string

// IPKey keys by the connection's remote IP. It deliberately ignores
// X-Forwarded-For (spoofable); supply your own KeyFunc behind a trusted proxy.
func IPKey(r *http.Request) string { return hostOnly(r.RemoteAddr) }

func hostOnly(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

// HTTP wraps a net/http handler. key nil means IPKey.
func (l *Limiter) HTTP(key KeyFunc) func(http.Handler) http.Handler {
	if key == nil {
		key = IPKey
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			res := l.Allow(r.Context(), key(r))
			for k, v := range res.headers() {
				w.Header().Set(k, v)
			}
			if !res.Allowed {
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Huma returns a huma middleware. key nil means the remote IP.
func (l *Limiter) Huma(key func(ctx huma.Context) string) func(huma.Context, func(huma.Context)) {
	if key == nil {
		key = func(ctx huma.Context) string { return hostOnly(ctx.RemoteAddr()) }
	}
	return func(ctx huma.Context, next func(huma.Context)) {
		res := l.Allow(ctx.Context(), key(ctx))
		for k, v := range res.headers() {
			ctx.SetHeader(k, v)
		}
		if !res.Allowed {
			ctx.SetStatus(http.StatusTooManyRequests)
			_, _ = ctx.BodyWriter().Write([]byte("Too Many Requests"))
			return
		}
		next(ctx)
	}
}

// Fiber returns a fiber handler. key nil means c.IP().
func (l *Limiter) Fiber(key func(c fiber.Ctx) string) fiber.Handler {
	if key == nil {
		key = func(c fiber.Ctx) string { return c.IP() }
	}
	return func(c fiber.Ctx) error {
		res := l.Allow(c.Context(), key(c))
		for k, v := range res.headers() {
			c.Set(k, v)
		}
		if !res.Allowed {
			return c.Status(http.StatusTooManyRequests).SendString("Too Many Requests")
		}
		return c.Next()
	}
}

// ---- in-memory store ----

type window struct {
	count   int
	resetAt time.Time
}

// MemoryStore is a process-local Store. Expired windows are swept lazily.
type MemoryStore struct {
	mu        sync.Mutex
	now       func() time.Time
	m         map[string]*window
	lastSweep time.Time
}

// NewMemoryStore creates an in-memory store; now nil means time.Now.
func NewMemoryStore(now func() time.Time) *MemoryStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryStore{now: now, m: map[string]*window{}}
}

// Hit implements Store.
func (s *MemoryStore) Hit(_ context.Context, key string, win time.Duration) (int, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if now.Sub(s.lastSweep) > win {
		for k, w := range s.m {
			if !now.Before(w.resetAt) {
				delete(s.m, k)
			}
		}
		s.lastSweep = now
	}
	w := s.m[key]
	if w == nil || !now.Before(w.resetAt) {
		w = &window{resetAt: now.Add(win)}
		s.m[key] = w
	}
	w.count++
	return w.count, w.resetAt, nil
}
