package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFiberHardening(t *testing.T) {
	s := CreateFiber("127.0.0.1", "0", ServerOpt{Origins: []string{"https://a.example"}})
	req := httptest.NewRequest("GET", "/version", nil)
	req.Header.Set("X-Request-ID", "bad id with spaces")
	resp, err := s.Engine.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatal("security headers missing")
	}
	id := resp.Header.Get("X-Request-ID")
	if id == "" || id == "bad id with spaces" {
		t.Fatalf("request id %q", id)
	}
	req = httptest.NewRequest("GET", "/ok", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	resp, _ = s.Engine.Test(req)
	if resp.Header.Get("X-Request-ID") != "abc-123" {
		t.Fatal("request id not propagated")
	}
	req = httptest.NewRequest("GET", "/version", nil)
	resp, _ = s.Engine.Test(req)
	buf := make([]byte, 1024)
	n, _ := resp.Body.Read(buf)
	if strings.Contains(string(buf[:n]), "origin") {
		t.Fatal("/version leaks origins")
	}
}
