// Package pgerr classifies PostgreSQL and GORM errors and escapes LIKE patterns.
package pgerr

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// PostgreSQL error codes this codebase branches on.
const (
	CodeUniqueViolation      = "23505"
	CodeForeignKeyViolation  = "23503"
	CodeCheckViolation       = "23514"
	CodeNotNullViolation     = "23502"
	CodeStringTooLong        = "22001"
	CodeInvalidText          = "22P02"
	CodeSerializationFailure = "40001"
	CodeDeadlockDetected     = "40P01"
)

// Code returns the PostgreSQL error code carried by err, or "".
func Code(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func isConstraintViolation(err error, code string, constraints ...string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		return false
	}
	if len(constraints) == 0 {
		return true
	}
	for _, c := range constraints {
		if pgErr.ConstraintName == c {
			return true
		}
	}
	return false
}

// IsUniqueViolation reports whether err is a unique-index violation, optionally
// narrowed to specific constraint names.
func IsUniqueViolation(err error, constraints ...string) bool {
	return isConstraintViolation(err, CodeUniqueViolation, constraints...)
}

// IsCheckViolation reports whether err violates a CHECK constraint.
func IsCheckViolation(err error, constraints ...string) bool {
	return isConstraintViolation(err, CodeCheckViolation, constraints...)
}

// IsForeignKeyViolation reports whether err is a foreign-key violation,
// optionally narrowed to specific constraint names.
func IsForeignKeyViolation(err error, constraints ...string) bool {
	return isConstraintViolation(err, CodeForeignKeyViolation, constraints...)
}

// IsRetryable reports whether err is a transient serialization or deadlock
// failure that the caller may safely retry.
func IsRetryable(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == CodeSerializationFailure || pgErr.Code == CodeDeadlockDetected
}

// IsNoRows reports whether a query returned no rows.
func IsNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) || errors.Is(err, gorm.ErrRecordNotFound)
}

// EscapeLike neutralises the LIKE metacharacters in user-supplied search text so
// a pattern built from it matches literally. Pair it with ESCAPE '\'.
func EscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
