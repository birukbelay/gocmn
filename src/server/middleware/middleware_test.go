package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/golang-jwt/jwt/v5"

	"github.com/birukbelay/gocmn/src/consts"
	"github.com/birukbelay/gocmn/src/crypto"
	"github.com/birukbelay/gocmn/src/httpx"
)

const secret = "test-secret"

type revStub struct {
	revoked bool
	err     error
}

func (r revStub) IsRevoked(context.Context, string) (bool, error)          { return r.revoked, r.err }
func (r revStub) IsTokenBlacklisted(context.Context, string) (bool, error) { return false, nil }

type roleStub struct {
	allowed bool
	err     error
}

func (r roleStub) GetUserRoles(context.Context, string, string) ([]string, error) { return nil, nil }
func (r roleStub) HasPermission(context.Context, string, string, consts.OperationId) (bool, error) {
	return r.allowed, r.err
}

func token(t *testing.T, claims crypto.CustomClaims, exp time.Duration) string {
	claims.IssuedAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(exp))
	tok, err := crypto.Generate(secret, &claims)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func api(t *testing.T, m *AuthMiddleware, authz func(huma.Context, func(huma.Context))) humatest.TestAPI {
	cfg := huma.DefaultConfig("t", "1")
	httpx.Configure(&cfg)
	_, a := humatest.New(t, cfg)
	a.UseMiddleware(httpx.Correlate())
	huma.Register(a, huma.Operation{
		Method: "GET", Path: "/x", Middlewares: huma.Middlewares{m.Authenticate(), authz},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body string }, error) {
		return &struct{ Body string }{"ok"}, nil
	})
	return a
}

func TestAuthenticateResponses(t *testing.T) {
	m := NewAuthMiddleware(NewJWTTokenVerifier(secret), nil, nil)
	pass := func(c huma.Context, next func(huma.Context)) { next(c) }
	a := api(t, m, pass)
	good := token(t, crypto.CustomClaims{UserId: "u"}, time.Hour)
	expired := token(t, crypto.CustomClaims{UserId: "u"}, -time.Minute)

	tests := []struct {
		name, auth string
		status     int
		code       string
		challenge  string
	}{
		{"missing", "", 401, "auth.unauthenticated", "Bearer"},
		{"malformed scheme", "Basic abc", 401, "auth.unauthenticated", `error="invalid_request"`},
		{"undefined", "Bearer undefined", 401, "auth.unauthenticated", `error="invalid_request"`},
		{"garbage", "Bearer not.a.jwt", 401, "auth.unauthenticated", `error="invalid_token"`},
		{"expired", "Bearer " + expired, 401, "auth.unauthenticated", "the access token expired"},
		{"ok", "Bearer " + good, 200, "", ""},
		{"scheme case", "bearer " + good, 200, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var resp = a.Get("/x")
			if tt.auth != "" {
				resp = a.Get("/x", "Authorization: "+tt.auth)
			}
			if resp.Code != tt.status {
				t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
			}
			if tt.status == 200 {
				return
			}
			if ct := resp.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("content-type %q", ct)
			}
			wa := resp.Header().Get("WWW-Authenticate")
			if !strings.HasPrefix(wa, "Bearer") || !strings.Contains(wa, tt.challenge) {
				t.Errorf("WWW-Authenticate %q want %q", wa, tt.challenge)
			}
			if !strings.Contains(resp.Body.String(), `"code":"`+tt.code+`"`) || !strings.Contains(resp.Body.String(), `"correlation_id"`) {
				t.Errorf("body %s", resp.Body.String())
			}
		})
	}
}

func TestRevocation(t *testing.T) {
	good := token(t, crypto.CustomClaims{UserId: "u", SessionId: "s"}, time.Hour)
	pass := func(c huma.Context, next func(huma.Context)) { next(c) }

	a := api(t, NewAuthMiddleware(NewJWTTokenVerifier(secret), revStub{revoked: true}, nil), pass)
	resp := a.Get("/x", "Authorization: Bearer "+good)
	if resp.Code != 401 || !strings.Contains(resp.Body.String(), `"code":"auth.token_revoked"`) ||
		!strings.Contains(resp.Header().Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("revoked: %d %v %s", resp.Code, resp.Header(), resp.Body.String())
	}

	// store failure fails closed, as 503 (the user is not wrongly told they are revoked)
	a = api(t, NewAuthMiddleware(NewJWTTokenVerifier(secret), revStub{err: errors.New("redis down")}, nil), pass)
	resp = a.Get("/x", "Authorization: Bearer "+good)
	if resp.Code != 503 || resp.Header().Get("Retry-After") == "" || strings.Contains(resp.Body.String(), "redis") {
		t.Fatalf("store down: %d %v %s", resp.Code, resp.Header(), resp.Body.String())
	}
}

func TestAuthorizeIs403(t *testing.T) {
	admin := token(t, crypto.CustomClaims{UserId: "u", Role: "admin"}, time.Hour)
	user := token(t, crypto.CustomClaims{UserId: "u", Role: "user"}, time.Hour)

	m := NewAuthMiddleware(NewJWTTokenVerifier(secret), nil, nil)
	a := api(t, m, m.Authorize("op", []string{"admin"}))
	if r := a.Get("/x", "Authorization: Bearer "+admin); r.Code != 200 {
		t.Fatalf("admin %d", r.Code)
	}
	r := a.Get("/x", "Authorization: Bearer "+user)
	if r.Code != http.StatusForbidden || !strings.Contains(r.Body.String(), `"code":"auth.forbidden"`) || r.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("user %d %s", r.Code, r.Body.String())
	}

	md := NewAuthMiddleware(NewJWTTokenVerifier(secret), nil, roleStub{allowed: false})
	a = api(t, md, md.Authorize("op", []string{"admin"}))
	if r := a.Get("/x", "Authorization: Bearer "+admin); r.Code != 403 {
		t.Fatalf("dynamic denied %d", r.Code)
	}
	md = NewAuthMiddleware(NewJWTTokenVerifier(secret), nil, roleStub{err: errors.New("db down")})
	a = api(t, md, md.Authorize("op", []string{"admin"}))
	if r := a.Get("/x", "Authorization: Bearer "+admin); r.Code != 503 || strings.Contains(r.Body.String(), "db down") {
		t.Fatalf("dynamic error %d %s", r.Code, r.Body.String())
	}
}

func TestAuthorizeOrg(t *testing.T) {
	m := NewAuthMiddleware(NewJWTTokenVerifier(secret), nil, nil)
	full := crypto.CustomClaims{UserId: "u", CompanyId: "c", OrgRole: "owner"}
	cases := []struct {
		name    string
		claims  crypto.CustomClaims
		allowed []string
		status  int
	}{
		{"member no role list", full, nil, 200},
		{"role matches", full, []string{"owner", "admin"}, 200},
		{"role differs", full, []string{"admin"}, 403},
		{"no org role", crypto.CustomClaims{UserId: "u", CompanyId: "c"}, nil, 403},
		{"no company", crypto.CustomClaims{UserId: "u", OrgRole: "owner"}, nil, 403},
		{"no company with roles", crypto.CustomClaims{UserId: "u", OrgRole: "owner"}, []string{"owner"}, 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := api(t, m, m.AuthorizeOrg("op", c.allowed))
			r := a.Get("/x", "Authorization: Bearer "+token(t, c.claims, time.Hour))
			if r.Code != c.status {
				t.Fatalf("%d %s", r.Code, r.Body.String())
			}
		})
	}
}
