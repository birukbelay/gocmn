package pgerr

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/birukbelay/gocmn/src/errs"
)

func TestTranslate(t *testing.T) {
	secret := "duplicate key value violates unique constraint \"uq_secret_table\""
	tests := []struct {
		name  string
		err   error
		kind  errs.Kind
		code  string
		field string
		retry time.Duration
		isNil bool
	}{
		{name: "unique", err: &pgconn.PgError{Code: "23505", Message: secret}, kind: errs.KindConflict, code: CodeConflict},
		{name: "unique wrapped", err: fmt.Errorf("x: %w", &pgconn.PgError{Code: "23505"}), kind: errs.KindConflict, code: CodeConflict},
		{name: "fk", err: &pgconn.PgError{Code: "23503"}, kind: errs.KindConflict, code: CodeForeignKey},
		{name: "not null", err: &pgconn.PgError{Code: "23502", ColumnName: "email"}, kind: errs.KindInvalid, code: CodeNotNull, field: "email"},
		{name: "check", err: &pgconn.PgError{Code: "23514"}, kind: errs.KindInvalid, code: CodeCheck},
		{name: "too long", err: &pgconn.PgError{Code: "22001"}, kind: errs.KindInvalid, code: CodeInvalidValue},
		{name: "serialization", err: &pgconn.PgError{Code: "40001"}, kind: errs.KindUnavailable, code: CodeRetryable, retry: time.Second},
		{name: "deadlock", err: &pgconn.PgError{Code: "40P01"}, kind: errs.KindUnavailable, code: CodeRetryable, retry: time.Second},
		{name: "lock", err: &pgconn.PgError{Code: "55P03"}, kind: errs.KindUnavailable, code: CodeDBUnavailable},
		{name: "connection class", err: &pgconn.PgError{Code: "08006"}, kind: errs.KindUnavailable, code: CodeDBUnavailable},
		{name: "gorm not found", err: gorm.ErrRecordNotFound, kind: errs.KindNotFound, code: CodeNotFound},
		{name: "sql no rows", err: sql.ErrNoRows, kind: errs.KindNotFound, code: CodeNotFound},
		{name: "gorm dup", err: gorm.ErrDuplicatedKey, kind: errs.KindConflict, code: CodeConflict},
		{name: "unknown pg", err: &pgconn.PgError{Code: "XX000"}, isNil: true},
		{name: "plain", err: errors.New("boom"), isNil: true},
		{name: "nil", err: nil, isNil: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Translate(tt.err)
			if tt.isNil {
				if got != nil {
					t.Fatalf("want nil, got %v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("got nil")
			}
			if got.Kind != tt.kind || got.Code != tt.code || got.RetryAfter != tt.retry {
				t.Fatalf("got kind=%v code=%q retry=%v", got.Kind, got.Code, got.RetryAfter)
			}
			if tt.field != "" && got.Fields[tt.field] == "" {
				t.Fatalf("missing field %q: %v", tt.field, got.Fields)
			}
			if strings.Contains(got.Message, "uq_secret") || !errors.Is(got, tt.err) && tt.err != nil && !errors.Is(got.Err, tt.err) {
				t.Fatalf("message leaks or cause lost: %q", got.Message)
			}
		})
	}
}

func TestTranslatePassesThroughErrs(t *testing.T) {
	orig := errs.Forbidden("x", "no")
	if Translate(fmt.Errorf("w: %w", orig)) != orig {
		t.Fatal("errs.Error should pass through")
	}
}
