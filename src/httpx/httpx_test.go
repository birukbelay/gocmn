package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/birukbelay/gocmn/src/errs"
	"github.com/birukbelay/gocmn/src/httpx"
)

type in struct {
	Body struct {
		Name string `json:"name" minLength:"3"`
	}
}
type out struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

func newAPI(t *testing.T) humatest.TestAPI {
	cfg := huma.DefaultConfig("t", "1")
	httpx.Configure(&cfg)
	_, api := humatest.New(t, cfg)
	api.UseMiddleware(httpx.Correlate())
	huma.Register(api, huma.Operation{Method: "POST", Path: "/v"}, func(ctx context.Context, i *in) (*out, error) {
		return &out{}, nil
	})
	for name, err := range map[string]error{
		"domain":   errs.Conflict("thing.exists", "That thing already exists.").WithField("name", "taken"),
		"internal": errors.New("pq: password authentication failed for user postgres"),
		"pgunique": &pgconn.PgError{Code: "23505", Message: "duplicate key uq_secret"},
		"retry":    &pgconn.PgError{Code: "40001"},
	} {
		err := err
		huma.Register(api, huma.Operation{Method: "GET", Path: "/e/" + name}, func(ctx context.Context, _ *struct{}) (*out, error) {
			return nil, err
		})
	}
	return api
}

func TestProblemShapes(t *testing.T) {
	api := newAPI(t)

	t.Run("validation", func(t *testing.T) {
		resp := api.Post("/v", map[string]any{"name": "x"}, "X-Request-ID: req-1")
		if resp.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status %d", resp.Code)
		}
		if ct := resp.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Fatalf("content-type %q", ct)
		}
		b := resp.Body.String()
		for _, want := range []string{`"code":"validation_failed"`, `"correlation_id":"req-1"`, `"instance":"/v"`, `"errors":[`, `"field":"name"`, `"status":422`} {
			if !strings.Contains(b, want) {
				t.Errorf("missing %s in %s", want, b)
			}
		}
		if resp.Header().Get("X-Request-ID") != "req-1" {
			t.Errorf("request id not echoed")
		}
	})
	t.Run("domain error", func(t *testing.T) {
		resp := api.Get("/e/domain")
		b := resp.Body.String()
		if resp.Code != 409 || !strings.Contains(b, `"code":"thing.exists"`) || !strings.Contains(b, "taken") {
			t.Fatalf("%d %s", resp.Code, b)
		}
	})
	t.Run("internal error never leaks", func(t *testing.T) {
		resp := api.Get("/e/internal")
		b := resp.Body.String()
		if resp.Code != 500 || strings.Contains(b, "password") || strings.Contains(b, "postgres") {
			t.Fatalf("%d %s", resp.Code, b)
		}
		if !strings.Contains(b, `"code":"internal_error"`) || !strings.Contains(b, `"correlation_id":"`) {
			t.Fatalf("%s", b)
		}
	})
	t.Run("pg unique -> 409", func(t *testing.T) {
		resp := api.Get("/e/pgunique")
		if resp.Code != 409 || strings.Contains(resp.Body.String(), "uq_secret") {
			t.Fatalf("%d %s", resp.Code, resp.Body.String())
		}
	})
	t.Run("retryable -> 503 Retry-After", func(t *testing.T) {
		resp := api.Get("/e/retry")
		if resp.Code != 503 || resp.Header().Get("Retry-After") != "1" {
			t.Fatalf("%d %v", resp.Code, resp.Header())
		}
	})
	t.Run("generated correlation id", func(t *testing.T) {
		resp := api.Get("/e/domain")
		if id := resp.Header().Get("X-Request-ID"); id == "" || !strings.Contains(resp.Body.String(), id) {
			t.Fatalf("id %q body %s", id, resp.Body.String())
		}
	})
	t.Run("unsafe incoming id replaced", func(t *testing.T) {
		resp := api.Get("/e/domain", "X-Request-ID: bad id <script>")
		if id := resp.Header().Get("X-Request-ID"); id == "" || strings.ContainsAny(id, " <") {
			t.Fatalf("id %q", id)
		}
	})
}

func TestNewErrorNeverEchoesCause(t *testing.T) {
	p := httpx.NewError(500, "boom", errors.New("secret dsn"))
	if strings.Contains(p.Detail, "secret") || p.Code != "internal_error" || p.Status != 500 {
		t.Fatalf("%+v", p)
	}
	p = httpx.NewError(404, "gone")
	if p.Code != "not_found" || p.Detail != "gone" {
		t.Fatalf("%+v", p)
	}
}

func TestFromErr(t *testing.T) {
	if httpx.FromErr(context.Background(), nil) != nil || httpx.Err(context.Background(), nil) != nil {
		t.Fatal("nil in, nil out")
	}
	p := httpx.FromErr(httpx.WithCorrelationID(context.Background(), "abc"), errs.NotFound("x", "nope"))
	if p.Status != 404 || p.CorrelationID != "abc" || p.Code != "x" {
		t.Fatalf("%+v", p)
	}
	p = httpx.NewProblem(context.Background(), 429, "", "slow").WithRetryAfter(1500 * time.Millisecond)
	if p.GetHeaders().Get("Retry-After") != "2" || p.Code != "rate_limited" {
		t.Fatalf("%+v %v", p, p.GetHeaders())
	}
	if httpx.RetryAfter(0) != "1" {
		t.Fatal("retry-after floor")
	}
}

func TestLinkHeader(t *testing.T) {
	u, _ := url.Parse("/items?q=a&limit=10&offset=10")
	got := httpx.LinkHeader(u, 45, 10, 10)
	for _, want := range []string{`rel="first"`, `rel="prev"`, `rel="next"`, `rel="last"`, "offset=0", "offset=20", "offset=40", "q=a"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	first := httpx.LinkHeader(u, 45, 10, 0)
	if strings.Contains(first, `rel="prev"`) {
		t.Errorf("first page has prev: %s", first)
	}
	last := httpx.LinkHeader(u, 45, 10, 40)
	if strings.Contains(last, `rel="next"`) || !strings.Contains(last, `rel="prev"`) {
		t.Errorf("last page: %s", last)
	}
	if httpx.LinkHeader(u, 0, 10, 0) == "" || httpx.LinkHeader(u, 5, 0, 0) != "" {
		t.Error("empty/zero limit handling")
	}
	l := httpx.NewList[int](nil, 0, 10, 0)
	if l.Items == nil {
		t.Error("nil items")
	}
}

func TestConditional(t *testing.T) {
	ts := time.Unix(100, 5)
	et := httpx.WeakETag(ts, 3)
	if !strings.HasPrefix(et, `W/"`) || et != httpx.WeakETag(ts, 3) || et == httpx.WeakETag(ts, 4) {
		t.Fatalf("etag %s", et)
	}
	ctx := context.Background()
	if httpx.CheckIfMatch(ctx, "", et) != nil || httpx.CheckIfMatch(ctx, et, et) != nil || httpx.CheckIfMatch(ctx, "*", et) != nil {
		t.Fatal("should pass")
	}
	err := httpx.CheckIfMatch(ctx, `W/"nope"`, et)
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != 412 || p.Code != "precondition_failed" {
		t.Fatalf("%v", err)
	}
	err = httpx.CheckIfNoneMatch(ctx, `"x", `+et, et)
	if !errors.As(err, &p) || p.Status != 304 {
		t.Fatalf("%v", err)
	}
	if httpx.CheckIfNoneMatch(ctx, `"x"`, et) != nil || httpx.CheckIfNoneMatch(ctx, "", et) != nil {
		t.Fatal("should not match")
	}
}

func TestLocation(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"/users", "42"}:    "/users/42",
		{"users/", "a/b"}:   "/users/a%2Fb",
		{"/api/v1/x/", "7"}: "/api/v1/x/7",
		{"", "7"}:           "",
		{"/users", ""}:      "",
	} {
		if got := httpx.Location(in[0], in[1]); got != want {
			t.Errorf("Location(%q,%q)=%q want %q", in[0], in[1], got, want)
		}
	}
}
