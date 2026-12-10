package generic

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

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
	r, err := c.UpdateOneById(ctx, &dtos.HumaReqBodyId[gPatch]{ID: "1", Body: body})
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
	_, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyId[gPatch]{ID: "1", Body: empty})
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != 400 || p.Code != "empty_patch" {
		t.Fatalf("empty body: %v", err)
	}

	_, err = c.UpdateOneById(ctx, &dtos.HumaReqBodyId[gPatch]{ID: "zzz", Body: body})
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
