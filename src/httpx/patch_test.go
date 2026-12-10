package httpx_test

import (
	"encoding/json"
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/birukbelay/gocmn/src/httpx"
)

type patchRow struct {
	ID     uint
	Name   string
	Active bool
	Note   *string
}
type patchBody struct {
	Name   httpx.Omittable[string] `json:"name"`
	Active httpx.Omittable[bool]   `json:"active"`
	Note   httpx.Omittable[string] `json:"note"`
}

func TestOmittableStates(t *testing.T) {
	var b patchBody
	if err := json.Unmarshal([]byte(`{"name":"x","active":false,"note":null}`), &b); err != nil {
		t.Fatal(err)
	}
	if !b.Name.Present() || b.Name.Value != "x" {
		t.Error("name")
	}
	if !b.Active.Present() || b.Active.Value {
		t.Error("explicit false must be Present")
	}
	if !b.Note.Cleared() || b.Note.Ptr() != nil {
		t.Error("null must be Cleared")
	}
	var empty patchBody
	_ = json.Unmarshal([]byte(`{}`), &empty)
	if empty.Name.Sent || empty.Name.Present() || empty.Name.Cleared() {
		t.Error("absent")
	}
}

func TestPatchColumns(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	_ = db.AutoMigrate(&patchRow{})
	note := "keep?"
	db.Create(&patchRow{Name: "a", Active: true, Note: &note})

	var b patchBody
	_ = json.Unmarshal([]byte(`{"active":false,"note":null}`), &b)
	cols, err := httpx.PatchColumns(db, &patchRow{}, b)
	if err != nil {
		t.Fatal(err)
	}
	if _, has := cols["name"]; has || len(cols) != 2 {
		t.Fatalf("absent field written: %v", cols)
	}
	if err := db.Model(&patchRow{}).Where("id = 1").Updates(cols).Error; err != nil {
		t.Fatal(err)
	}
	var got patchRow
	db.First(&got, 1)
	if got.Name != "a" || got.Active || got.Note != nil {
		t.Fatalf("got %+v", got)
	}

	var none patchBody
	_ = json.Unmarshal([]byte(`{}`), &none)
	if _, err := httpx.PatchColumns(db, &patchRow{}, none); !errors.Is(err, httpx.ErrEmptyPatch) {
		t.Fatalf("empty patch: %v", err)
	}
}
