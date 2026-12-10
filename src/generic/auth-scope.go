package generic

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// ErrAuthScopeIncomplete is returned (via the query) when exactly one of
// Opt.AuthKey / Opt.AuthVal is set: tenant scoping must never be silently
// dropped, so the query fails closed.
var ErrAuthScopeIncomplete = errors.New("incomplete auth scope: AuthKey and AuthVal must be set together")

// applyAuthScope adds the AuthKey = AuthVal condition. When neither is set it
// is a no-op; when only one is set the returned query matches nothing and
// carries ErrAuthScopeIncomplete, so Find/Updates/Delete/Create return it.
func applyAuthScope(query *gorm.DB, options *Opt) *gorm.DB {
	if options == nil {
		return query
	}
	hasKey, hasVal := options.AuthKey != nil, options.AuthVal != nil
	switch {
	case hasKey && hasVal:
		return query.Where(fmt.Sprintf("%s = ?", *options.AuthKey), options.AuthVal)
	case hasKey != hasVal:
		q := query.Where("1 = 0")
		_ = q.AddError(ErrAuthScopeIncomplete)
		return q
	}
	return query
}
