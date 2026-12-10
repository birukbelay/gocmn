package gorm_db

import (
	"testing"

	conf "github.com/birukbelay/gocmn/src/config"
)

func TestPostgresDSNQuoting(t *testing.T) {
	got := PostgresDSN(&conf.SqlDbConfig{Username: "u", DbName: "d", Password: `p w'\x`, SqlPort: "5432", SqlHost: "h"})
	want := `user='u' dbname='d' password='p w\'\\x' port='5432' host='h'`
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestNewGormDbESqliteAndBadDriver(t *testing.T) {
	db, err := NewGormDbE(&conf.SqlDbConfig{Driver: "sqlite", DbName: ":memory:"})
	if err != nil || db == nil {
		t.Fatalf("sqlite: %v", err)
	}
	if _, err := NewGormDbE(&conf.SqlDbConfig{Driver: "nope"}); err == nil {
		t.Fatal("expected error")
	}
}
