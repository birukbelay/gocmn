package handler_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/birukbelay/gocmn/src/base"
	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/generic"
	"github.com/birukbelay/gocmn/src/generic/handler"
	"github.com/birukbelay/gocmn/src/server"
)

type Widget struct {
	base.Base `mapstructure:",squash"`
	Name      string `json:"name" gorm:"uniqueIndex"`
	Note      string `json:"note"`
}
type WidgetCreate struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

func (WidgetCreate) SetOnCreate(string) {}

type WidgetUpdate struct {
	Note string `json:"note"`
}
type WidgetFilter struct {
	Name string `query:"name"`
}
type WidgetQuery struct {
	WidgetFilter
	dtos.PaginationInput
}

func (q WidgetQuery) GetFilter() (WidgetFilter, dtos.PaginationInput, *generic.Opt) {
	return q.WidgetFilter, q.PaginationInput, nil
}

func setup(t *testing.T) *server.FiberServer {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared&_pragma=foreign_keys(1)"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Widget{}); err != nil {
		t.Fatal(err)
	}
	db.Exec("DELETE FROM widgets")
	s := server.CreateFiber("127.0.0.1", "0", server.ServerOpt{Origins: []string{"https://a.example"}})
	ctrl := generic.NewGenericAuthController[Widget, WidgetCreate, WidgetUpdate, WidgetFilter, WidgetQuery](db, "", "")
	ctrl.GormConn = db
	handler.SetupAuthCrudRoutes(s.HumaRouter, "/widgets", ctrl, []handler.CrudAction{handler.ActionAll},
		handler.WithAuthStrategy(handler.StrategyNoAuth))
	return s
}

func do(t *testing.T, s *server.FiberServer, method, path, body string, hdr ...string) (*http.Response, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := s.Engine.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestCrudStatusCodes(t *testing.T) {
	s := setup(t)

	resp, body := do(t, s, "POST", "/widgets", `{"name":"a","note":"n"}`, "X-Request-ID", "rid-1")
	if resp.StatusCode != 201 {
		t.Fatalf("create %d %s", resp.StatusCode, body)
	}
	loc := resp.Header.Get("Location")
	if !strings.HasPrefix(loc, "/widgets/") || len(loc) < 12 {
		t.Fatalf("Location %q", loc)
	}

	resp, body = do(t, s, "GET", loc, "")
	if resp.StatusCode != 200 {
		t.Fatalf("get %d %s", resp.StatusCode, body)
	}

	resp, body = do(t, s, "PATCH", loc, `{"note":"changed"}`)
	if resp.StatusCode != 200 || !strings.Contains(body, "changed") {
		t.Fatalf("update want 200 got %d %s", resp.StatusCode, body)
	}

	// duplicate unique value -> 409 problem, no SQL text
	resp, body = do(t, s, "POST", "/widgets", `{"name":"a","note":"n"}`, "X-Request-ID", "rid-2")
	if resp.StatusCode != 409 || resp.Header.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("dup %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	for _, leak := range []string{"UNIQUE", "widgets.name", "sqlite", "constraint"} {
		if strings.Contains(body, leak) {
			t.Fatalf("leaks %q: %s", leak, body)
		}
	}
	if !strings.Contains(body, `"code":"conflict"`) || !strings.Contains(body, `"correlation_id":"rid-2"`) {
		t.Fatalf("dup body %s", body)
	}

	resp, body = do(t, s, "DELETE", loc, "")
	if resp.StatusCode != 200 {
		t.Fatalf("delete want 200 got %d %s", resp.StatusCode, body)
	}

	// second delete and update of a missing row -> 404 (was 417)
	resp, body = do(t, s, "DELETE", loc, "")
	if resp.StatusCode != 404 || !strings.Contains(body, `"code":"not_found"`) {
		t.Fatalf("delete missing %d %s", resp.StatusCode, body)
	}
	resp, body = do(t, s, "PATCH", loc, `{"note":"x"}`)
	if resp.StatusCode != 404 {
		t.Fatalf("update missing %d %s", resp.StatusCode, body)
	}
	resp, _ = do(t, s, "GET", loc, "")
	if resp.StatusCode != 404 {
		t.Fatalf("get missing %d", resp.StatusCode)
	}
}

func TestInternalErrorsDoNotLeak(t *testing.T) {
	s := setup(t)
	// break the table so the next query fails with a raw driver error
	ctrlDB, _ := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	ctrlDB.Exec("DROP TABLE widgets")
	resp, body := do(t, s, "GET", "/widgets", "", "X-Request-ID", "rid-9")
	if resp.StatusCode != 500 {
		t.Fatalf("want 500 got %d %s", resp.StatusCode, body)
	}
	for _, leak := range []string{"no such table", "sqlite", "SELECT"} {
		if strings.Contains(body, leak) {
			t.Fatalf("leaks %q: %s", leak, body)
		}
	}
	if !strings.Contains(body, `"code":"internal_error"`) || !strings.Contains(body, `"correlation_id":"rid-9"`) {
		t.Fatalf("body %s", body)
	}
}

func TestFiberProblemFallbacks(t *testing.T) {
	s := setup(t)
	resp, body := do(t, s, "GET", "/nope", "")
	if resp.StatusCode != 404 || resp.Header.Get("Content-Type") != "application/problem+json" || !strings.Contains(body, `"status":404`) {
		t.Fatalf("404 %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	resp, body = do(t, s, "PUT", "/widgets", `{}`)
	if resp.StatusCode != 405 || resp.Header.Get("Allow") == "" || resp.Header.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("405 %d allow=%q ct=%q %s", resp.StatusCode, resp.Header.Get("Allow"), resp.Header.Get("Content-Type"), body)
	}
}
