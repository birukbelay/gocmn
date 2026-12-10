package ratelimit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFixedWindow(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(Config{Limit: 2, Window: 10 * time.Second, Now: func() time.Time { return now }})
	ctx := context.Background()
	if !l.Allow(ctx, "a").Allowed || !l.Allow(ctx, "a").Allowed {
		t.Fatal("first two must pass")
	}
	r := l.Allow(ctx, "a")
	if r.Allowed || r.Remaining != 0 || r.RetryAfterSeconds() != 10 {
		t.Fatalf("third: %+v", r)
	}
	if !l.Allow(ctx, "b").Allowed {
		t.Fatal("other key independent")
	}
	now = now.Add(10 * time.Second)
	if !l.Allow(ctx, "a").Allowed {
		t.Fatal("new window")
	}
}

type errStore struct{}

func (errStore) Hit(context.Context, string, time.Duration) (int, time.Time, error) {
	return 0, time.Time{}, errors.New("down")
}

func TestStoreErrorPolicy(t *testing.T) {
	if New(Config{Store: errStore{}}).Allow(context.Background(), "k").Allowed {
		t.Fatal("fail closed by default")
	}
	if !New(Config{Store: errStore{}, FailOpen: true}).Allow(context.Background(), "k").Allowed {
		t.Fatal("fail open")
	}
}

func TestHTTPMiddleware429(t *testing.T) {
	l := New(Config{Limit: 1, Window: time.Minute})
	h := l.HTTP(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	do := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "1.2.3.4:5555"
		h.ServeHTTP(rec, req)
		return rec
	}
	if r := do(); r.Code != 200 || r.Header().Get("RateLimit-Remaining") != "0" {
		t.Fatalf("first: %d %v", r.Code, r.Header())
	}
	r := do()
	if r.Code != 429 || r.Header().Get("Retry-After") == "" || r.Header().Get("RateLimit-Limit") != "1" {
		t.Fatalf("second: %d %v", r.Code, r.Header())
	}
}
