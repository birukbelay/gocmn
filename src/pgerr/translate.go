package pgerr

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/birukbelay/gocmn/src/errs"
)

// Stable codes produced by Translate.
const (
	CodeNotFound            = "not_found"
	CodeConflict            = "conflict"
	CodeForeignKey          = "foreign_key_violation"
	CodeNotNull             = "not_null_violation"
	CodeCheck               = "check_violation"
	CodeInvalidValue        = "invalid_value"
	CodeRetryable           = "retryable"
	CodeDBUnavailable       = "database_unavailable"
	sqlstateQueryCanceled   = "57014"
	sqlstateLockNotAvail    = "55P03"
	sqlstateTooManyConns    = "53300"
	sqlstateCannotConnect   = "57P03"
	sqlstateConnectionClass = "08" // connection exception class
)

// Translate maps a database error onto a safe *errs.Error, or returns nil when
// err is not one it recognises (the caller then treats it as internal). It uses
// pgconn.PgError SQLSTATE codes and gorm sentinels, never error text. The
// original error is kept as the wrapped cause for logging.
//
//	23505 unique        -> Conflict   "conflict"
//	23503 foreign key   -> Conflict   "foreign_key_violation"
//	23502 not null      -> Invalid    "not_null_violation" (field = column)
//	23514 check         -> Invalid    "check_violation"
//	22001/22P02/22003.. -> Invalid    "invalid_value"
//	40001/40P01         -> Unavailable "retryable" (Retry-After 1s)
//	55P03/57014/53300/57P03/08xxx -> Unavailable "database_unavailable"
//	gorm.ErrRecordNotFound / sql.ErrNoRows -> NotFound "not_found"
func Translate(err error) *errs.Error {
	if err == nil {
		return nil
	}
	if e, ok := errs.From(err); ok {
		return e
	}
	if IsNoRows(err) {
		return errs.NotFound(CodeNotFound, "The requested record was not found.").Wrap(err)
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return errs.Conflict(CodeConflict, "A record with the same unique values already exists.").Wrap(err)
	}
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return errs.Conflict(CodeForeignKey, "The record references, or is referenced by, another record.").Wrap(err)
	}
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return nil
	}
	switch pg.Code {
	case CodeUniqueViolation:
		return errs.Conflict(CodeConflict, "A record with the same unique values already exists.").Wrap(err)
	case CodeForeignKeyViolation:
		return errs.Conflict(CodeForeignKey, "The record references, or is referenced by, another record.").Wrap(err)
	case CodeNotNullViolation:
		e := errs.Invalid(CodeNotNull, "A required field is missing.").Wrap(err)
		if pg.ColumnName != "" {
			e.WithField(pg.ColumnName, "is required")
		}
		return e
	case CodeCheckViolation:
		return errs.Invalid(CodeCheck, "A value violates a constraint.").Wrap(err)
	case CodeStringTooLong, CodeInvalidText, "22003", "22007", "22008", "22P05":
		return errs.Invalid(CodeInvalidValue, "A value is too long or has an invalid format.").Wrap(err)
	case CodeSerializationFailure, CodeDeadlockDetected:
		return errs.Unavailable(CodeRetryable, "The operation conflicted with another one. Retry it.").
			Wrap(err).WithRetryAfter(time.Second)
	case sqlstateLockNotAvail, sqlstateQueryCanceled, sqlstateTooManyConns, sqlstateCannotConnect:
		return errs.Unavailable(CodeDBUnavailable, "The database is temporarily unavailable.").Wrap(err)
	}
	if len(pg.Code) >= 2 && pg.Code[:2] == sqlstateConnectionClass {
		return errs.Unavailable(CodeDBUnavailable, "The database is temporarily unavailable.").Wrap(err)
	}
	return nil
}
