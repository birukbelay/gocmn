package generic

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/birukbelay/gocmn/src/base"
	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/errs"
	"github.com/birukbelay/gocmn/src/httpx"
	"github.com/birukbelay/gocmn/src/util"
)

type gItem struct {
	base.Base
	Name  string `gorm:"uniqueIndex"`
	Flag  bool
	Note  *string
	OrgID string
}
type gFilter struct {
	Name  string
	OrgID string
}
type gPatch struct {
	Flag httpx.Omittable[bool]   `json:"flag"`
	Note httpx.Omittable[string] `json:"note"`
	Name httpx.Omittable[string] `json:"name"`
}
type gQuery struct{}

func (gQuery) GetFilter() (gFilter, dtos.PaginationInput, *Opt) {
	return gFilter{}, dtos.PaginationInput{}, nil
}

func gdb(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&gItem{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestUpdateDeleteStatuses(t *testing.T) {
	db := gdb(t)
	ctx := context.Background()
	n := "x"
	db.Create(&gItem{Base: base.Base{ID: "1"}, Name: "a", Note: &n, OrgID: "o"})
	db.Create(&gItem{Base: base.Base{ID: "2"}, Name: "b", OrgID: "o"})

	r, err := DbUpdateOneById[gItem](db, ctx, "1", map[string]any{"flag": true}, &Opt{})
	if err != nil || r.Status != http.StatusOK {
		t.Fatalf("update %v %d", err, r.Status)
	}
	r, err = DbUpdateOneById[gItem](db, ctx, "nope", map[string]any{"flag": true}, &Opt{})
	if r.Status != 404 || errs.KindOf(err) != errs.KindNotFound {
		t.Fatalf("update missing %v %d", err, r.Status)
	}
	m, err := DbDeleteMany[gItem](db, ctx, gFilter{OrgID: "o"}, &Opt{})
	if err != nil || m.Status != 200 || m.Body != 2 {
		t.Fatalf("delete many %v %+v", err, m)
	}
	m, err = DbDeleteMany[gItem](db, ctx, gFilter{OrgID: "o"}, &Opt{})
	if m.Status != 404 || errs.KindOf(err) != errs.KindNotFound {
		t.Fatalf("delete many none %v %+v", err, m)
	}
	d, err := DbDeleteOneById[gItem](db, ctx, "1", &Opt{})
	if d.Status != 404 || errs.KindOf(err) != errs.KindNotFound {
		t.Fatalf("delete missing %v %d", err, d.Status)
	}
}

func TestDbErrorsAreSafe(t *testing.T) {
	db := gdb(t)
	ctx := httpx.WithCorrelationID(context.Background(), "cid")
	db.Create(&gItem{Base: base.Base{ID: "1"}, Name: "dup"})
	r, err := DbCreateOneT[gItem](db, ctx, gItem{Base: base.Base{ID: "2"}, Name: "dup"}, nil)
	if r.Status != 409 || errs.CodeOf(err) != "conflict" || strings.Contains(r.Error, "UNIQUE") {
		t.Fatalf("dup %d %q %v", r.Status, r.Error, err)
	}
	db.Exec("DROP TABLE g_items")
	r2, err := DbGetOne[gItem](db, ctx, gFilter{Name: "x"}, nil)
	if r2.Status != 500 || strings.Contains(r2.Error, "no such table") || errs.CodeOf(err) != "internal_error" {
		t.Fatalf("internal %d %q %v", r2.Status, r2.Error, err)
	}
}

func TestAuthKeyMustBeIdentifier(t *testing.T) {
	db := gdb(t)
	db.Create(&gItem{Base: base.Base{ID: "1"}, Name: "a", OrgID: "o"})
	v := "o"
	for _, key := range []string{"org_id", "g_items.org_id"} {
		k := key
		var rows []gItem
		if err := applyAuthScope(db.Model(&gItem{}), &Opt{AuthKey: &k, AuthVal: &v}).Find(&rows).Error; err != nil || len(rows) != 1 {
			t.Fatalf("%q: %v %d", key, err, len(rows))
		}
	}
	for _, key := range []string{"", "org_id = org_id OR 1", "org_id; DROP TABLE g_items", "a b", "1x", "x.y.z", "org_id--"} {
		k := key
		var rows []gItem
		err := applyAuthScope(db.Model(&gItem{}), &Opt{AuthKey: &k, AuthVal: &v}).Find(&rows).Error
		if !errors.Is(err, ErrAuthKeyInvalid) || len(rows) != 0 {
			t.Fatalf("%q should fail closed: %v %d", key, err, len(rows))
		}
	}
}

func TestPatchController(t *testing.T) {
	db := gdb(t)
	n := "keep"
	db.Create(&gItem{Base: base.Base{ID: "1"}, Name: "a", Flag: true, Note: &n})
	c := NewPatchController[gItem, gItem, gPatch, gFilter, gQuery](db)
	ctx := context.Background()

	var body gPatch
	_ = json.Unmarshal([]byte(`{"flag":false,"note":null}`), &body)
	r, err := c.UpdateOneById(ctx, &dtos.HumaReqBodyIdIfMatch[gPatch]{ID: "1", Body: body})
	if err != nil || r.Status != 200 {
		t.Fatalf("patch %v", err)
	}
	var got gItem
	db.First(&got, "id = ?", "1")
	if got.Flag || got.Note != nil || got.Name != "a" {
		t.Fatalf("patched %+v", got)
	}

	var empty gPatch
	_ = json.Unmarshal([]byte(`{}`), &empty)
	_, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyIdIfMatch[gPatch]{ID: "1", Body: empty})
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != 400 || p.Code != "empty_patch" {
		t.Fatalf("empty body: %v", err)
	}

	_, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyIdIfMatch[gPatch]{ID: "zzz", Body: body})
	if !errors.As(err, &p) || p.Status != 404 {
		t.Fatalf("missing: %v", err)
	}
}

func TestWithLocation(t *testing.T) {
	r := &dtos.HumaResponse[dtos.GResp[gItem]]{Status: 201}
	r.Body.Body = gItem{Base: base.Base{ID: "abc"}}
	if dtos.WithLocation(r, "/items").Location != "/items/abc" {
		t.Fatalf("location %q", r.Location)
	}
	r2 := &dtos.HumaResponse[dtos.GResp[gItem]]{Status: 200}
	r2.Body.Body = gItem{Base: base.Base{ID: "abc"}}
	if dtos.WithLocation(r2, "/items").Location != "" {
		t.Fatal("only 201 gets Location")
	}
}

func TestCursorColumnIsValidated(t *testing.T) {
	db := gdb(t)
	evil := util.EncodeCursor("name; DROP TABLE g_items", "v", "1", true)
	_, _, _, err := CreateCursorQuery(db, evil, "created_at desc", "desc")
	if err == nil {
		t.Fatal("cursor with a non-identifier column must be rejected")
	}
	ok := util.EncodeCursor("created_at", "2020-01-01", "1", true)
	if _, _, _, err := CreateCursorQuery(db, ok, "created_at desc", "desc"); err != nil {
		t.Fatal(err)
	}
}

// TestPatchControllerConditional covers RFC 9110 conditional requests on PatchController:
// strong ETag on read and write, 304 on If-None-Match, 412 on a stale or weak If-Match.
func TestPatchControllerConditional(t *testing.T) {
	// Step 1: a UTC clock, so SQLite's text timestamps compare like Postgres timestamptz
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true, NowFunc: func() time.Time { return time.Now().UTC() }})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&gItem{}); err != nil {
		t.Fatal(err)
	}
	db.Create(&gItem{Base: base.Base{ID: "1"}, Name: "a"})
	c := NewPatchController[gItem, gItem, gPatch, gFilter, gQuery](db)
	ctx := context.Background()
	var p *httpx.Problem
	patch := func(raw string) gPatch {
		var b gPatch
		_ = json.Unmarshal([]byte(raw), &b)
		return b
	}

	// Step 2: GET returns a strong tag; If-None-Match with it is a 304
	r, err := c.GetOneById(ctx, &dtos.HumaInputIdConditional{ID: "1"})
	if err != nil || r.ETag == "" || strings.HasPrefix(r.ETag, "W/") {
		t.Fatalf("get: %v etag %q", err, r.ETag)
	}
	tag := r.ETag
	if _, err := c.GetOneById(ctx, &dtos.HumaInputIdConditional{ID: "1", IfNoneMatch: tag}); !errors.As(err, &p) || p.Status != 304 {
		t.Fatalf("If-None-Match: %v", err)
	}

	// Step 3: PATCH with the current tag succeeds and returns a new tag
	r, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyIdIfMatch[gPatch]{ID: "1", IfMatch: tag, Body: patch(`{"flag":true}`)})
	if err != nil || r.ETag == "" || r.ETag == tag {
		t.Fatalf("conditional patch: %v old %q new %q", err, tag, r.ETag)
	}
	fresh := r.ETag

	// Step 4: the old tag, a weak tag and a foreign tag are all refused with 412; the row is unchanged
	for _, h := range []string{tag, "W/" + fresh, `"not-ours"`} {
		_, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyIdIfMatch[gPatch]{ID: "1", IfMatch: h, Body: patch(`{"flag":false}`)})
		if !errors.As(err, &p) || p.Status != 412 || p.Code != "precondition_failed" {
			t.Fatalf("If-Match %s: %v", h, err)
		}
	}
	var got gItem
	db.First(&got, "id = ?", "1")
	if !got.Flag {
		t.Fatal("a refused PATCH changed the row")
	}

	// Step 5: a missing row is still 404, and "*" behaves like no precondition
	if _, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyIdIfMatch[gPatch]{ID: "zzz", IfMatch: fresh, Body: patch(`{"flag":false}`)}); !errors.As(err, &p) || p.Status != 404 {
		t.Fatalf("missing row: %v", err)
	}
	if _, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyIdIfMatch[gPatch]{ID: "1", IfMatch: "*", Body: patch(`{"flag":false}`)}); err != nil {
		t.Fatalf("If-Match *: %v", err)
	}
}
