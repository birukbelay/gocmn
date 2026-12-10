package generic

import (
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type scopedRow struct {
	ID    uint
	OrgID string
}

func TestApplyAuthScopeFailsClosed(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	_ = db.AutoMigrate(&scopedRow{})
	db.Create(&scopedRow{OrgID: "a"})
	db.Create(&scopedRow{OrgID: "b"})
	k, v := "org_id", "a"

	var rows []scopedRow
	if err := applyAuthScope(db.Model(&scopedRow{}), &Opt{AuthKey: &k, AuthVal: &v}).Find(&rows).Error; err != nil || len(rows) != 1 {
		t.Fatalf("both set: %v %d", err, len(rows))
	}
	rows = nil
	if err := applyAuthScope(db.Model(&scopedRow{}), nil).Find(&rows).Error; err != nil || len(rows) != 2 {
		t.Fatalf("none set: %v %d", err, len(rows))
	}
	for _, o := range []*Opt{{AuthKey: &k}, {AuthVal: &v}} {
		rows = nil
		err := applyAuthScope(db.Model(&scopedRow{}), o).Find(&rows).Error
		if !errors.Is(err, ErrAuthScopeIncomplete) || len(rows) != 0 {
			t.Fatalf("partial: %v %d", err, len(rows))
		}
	}
	// the shared db must not be poisoned
	rows = nil
	if err := db.Find(&rows).Error; err != nil || len(rows) != 2 {
		t.Fatalf("root poisoned: %v", err)
	}
}
