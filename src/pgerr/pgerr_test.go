package pgerr

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func TestEscapeLike(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"spring exercise", "spring exercise"},
		{"50%", `50\%`},
		{"a_b", `a\_b`},
		{`C:\temp`, `C:\\temp`},
		{`%_\`, `\%\_\\`},
		{"100%_real", `100\%\_real`},
	}
	for _, tt := range tests {
		if got := EscapeLike(tt.in); got != tt.want {
			t.Errorf("EscapeLike(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestErrorClassifiers(t *testing.T) {
	uniq := fmt.Errorf("wrap: %w", &pgconn.PgError{Code: CodeUniqueViolation, ConstraintName: "uq_email"})
	if !IsUniqueViolation(uniq) || !IsUniqueViolation(uniq, "uq_email") || IsUniqueViolation(uniq, "other") {
		t.Fatalf("unexpected IsUniqueViolation result")
	}
	if IsCheckViolation(uniq) || IsForeignKeyViolation(uniq) {
		t.Fatalf("unique violation matched wrong classifier")
	}

	chk := &pgconn.PgError{Code: CodeCheckViolation, ConstraintName: "chk_positive"}
	if !IsCheckViolation(chk) || !IsCheckViolation(chk, "chk_positive") || IsCheckViolation(chk, "other") {
		t.Fatalf("unexpected IsCheckViolation result")
	}

	fk := &pgconn.PgError{Code: CodeForeignKeyViolation, ConstraintName: "fk_user"}
	if !IsForeignKeyViolation(fk) || !IsForeignKeyViolation(fk, "fk_user") || IsForeignKeyViolation(fk, "other") {
		t.Fatalf("unexpected IsForeignKeyViolation result")
	}

	if !IsRetryable(&pgconn.PgError{Code: CodeSerializationFailure}) ||
		!IsRetryable(&pgconn.PgError{Code: CodeDeadlockDetected}) ||
		IsRetryable(uniq) {
		t.Fatalf("unexpected IsRetryable result")
	}

	for _, err := range []error{pgx.ErrNoRows, sql.ErrNoRows, gorm.ErrRecordNotFound, fmt.Errorf("wrap: %w", gorm.ErrRecordNotFound)} {
		if !IsNoRows(err) {
			t.Fatalf("expected IsNoRows(%v) to be true", err)
		}
	}
	if IsNoRows(uniq) {
		t.Fatalf("unexpected IsNoRows for pg unique error")
	}
}
