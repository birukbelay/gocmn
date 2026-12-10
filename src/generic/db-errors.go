package generic

import (
	"context"
	"net/http"

	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/errs"
	"github.com/birukbelay/gocmn/src/httpx"
	"github.com/birukbelay/gocmn/src/pgerr"
	"github.com/birukbelay/gocmn/src/resp_const"
)

// dbError classifies a database error as a safe *errs.Error. Recognised
// failures (missing row, unique/FK/not-null/check violation, serialization)
// keep a meaningful status and code. Anything else is an internal error whose
// text is logged with the correlation id and never sent to the client.
func dbError(ctx context.Context, err error) *errs.Error {
	if e := pgerr.Translate(err); e != nil {
		return e
	}
	e := errs.Internal(httpx.CodeInternal, "An unexpected error occurred.").Wrap(err)
	httpx.LogError(ctx, "database operation failed", err)
	e.Logged = true
	return e
}

// dbFail builds the GResp and the (classified) error for a failed query.
func dbFail[T any](ctx context.Context, err error) (dtos.GResp[T], error) {
	e := dbError(ctx, err)
	return dtos.GResp[T]{
		Status: httpx.StatusFor(e.Kind),
		Code:   resp_const.FAIL,
		Error:  e.Message,
	}, e
}

// dbFailP is dbFail for paginated responses.
func dbFailP[T any](ctx context.Context, err error) (dtos.PResp[T], error) {
	e := dbError(ctx, err)
	return dtos.PResp[T]{
		Status: httpx.StatusFor(e.Kind),
		Code:   resp_const.FAIL,
		Error:  e.Message,
	}, e
}

// dbNoRows is the 404 for an update or delete that matched no row.
func dbNoRows[T any](msg string) (dtos.GResp[T], error) {
	return dtos.GResp[T]{
		Status: http.StatusNotFound,
		Code:   resp_const.FAIL,
		Error:  msg,
	}, errs.NotFound(httpx.CodeNotFound, "%s", msg)
}

// badInputP is a 400 for a paginated query whose client-supplied input is invalid.
func badInputP[T any](code, msg string, cause error) (dtos.PResp[T], error) {
	return dtos.PResp[T]{Status: http.StatusBadRequest, Code: resp_const.BadRequest, Error: msg},
		errs.Invalid(code, "%s", msg).Wrap(cause)
}
