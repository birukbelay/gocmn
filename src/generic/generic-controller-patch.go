package generic

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	models "github.com/birukbelay/gocmn/src/base"
	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/httpx"
	respC "github.com/birukbelay/gocmn/src/resp_const"
)

// PatchController is IGenericController with a PATCH that honours
// httpx.Omittable fields. U must be a struct of httpx.Omittable[T] fields named
// like the model's fields (see httpx.PatchColumns):
//
//   - a field absent from the body is left untouched,
//   - an explicit value (false, 0, "") is written,
//   - an explicit null clears the column (NULL for pointer columns),
//   - a body that sets no known field is a 400 (code empty_patch).
//
// When the model has an UpdatedAt field (time.Time or *time.Time), GetOneById
// and UpdateOneById also speak RFC 9110 conditional requests: responses carry a
// strong ETag built from UpdatedAt, GET honours If-None-Match (304), and PATCH
// honours If-Match (412 when the row changed since the client read it). The
// If-Match check is part of the UPDATE's WHERE clause, so it cannot race.
// Bodies may be sent as application/json or application/merge-patch+json
// (RFC 7396; see httpx.Configure).
type PatchController[T, C, U, F any, Q Queryable[F]] struct {
	*IGenericController[T, C, U, F, Q]
}

// NewPatchController builds a PatchController on db.
func NewPatchController[T, C, U, F any, Q Queryable[F]](db *gorm.DB) *PatchController[T, C, U, F, Q] {
	return &PatchController[T, C, U, F, Q]{NewGenericController[T, C, U, F, Q](db)}
}

// GetOneById overrides the embedded read: it adds the ETag header and answers
// 304 Not Modified while If-None-Match still matches.
func (c *PatchController[T, C, U, F, Q]) GetOneById(ctx context.Context, in *dtos.HumaInputIdConditional) (*dtos.HumaResponse[dtos.GResp[T]], error) {
	// Step 1: read the row as the embedded controller does
	resp, err := DbGetOneByID[T](c.GormConn, ctx, in.ID, &Opt{})
	out, err := dtos.HumaReturnG(resp, err)
	if err != nil {
		return out, err
	}
	// Step 2: tag it; a matching If-None-Match turns the answer into a 304 (no body)
	out.ETag = entityTag(&out.Body.Body)
	if out.ETag != "" {
		if err := httpx.CheckIfNoneMatch(ctx, in.IfNoneMatch, out.ETag); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// UpdateOneById overrides the embedded update with Omittable semantics and an
// optional If-Match precondition.
func (c *PatchController[T, C, U, F, Q]) UpdateOneById(ctx context.Context, in *dtos.HumaReqBodyIdIfMatch[U]) (*dtos.HumaResponse[dtos.GResp[T]], error) {
	// Step 1: the columns the body really sets (absent fields untouched, null clears)
	cols, err := httpx.PatchColumns(c.GormConn, new(T), in.Body)
	if err != nil {
		return nil, httpx.Err(ctx, err)
	}
	// Step 2: no If-Match (or "*", which any existing row matches): the plain update
	var resp dtos.GResp[T]
	if ifMatch := strings.TrimSpace(in.IfMatch); ifMatch == "" || ifMatch == "*" {
		resp, err = DbUpdateOneById[T](c.GormConn, ctx, in.ID, cols, &Opt{})
	} else {
		// Step 3: If-Match: update only while updated_at still equals the tagged value
		resp, err = c.updateIfUnchanged(ctx, in.ID, ifMatch, cols)
	}
	// Step 4: answer with the new entity tag
	out, err := dtos.HumaReturnG(resp, err)
	if err == nil {
		out.ETag = entityTag(&out.Body.Body)
	}
	return out, err
}

// updateIfUnchanged runs the UPDATE with "AND updated_at IN (<tag times>)". When no
// row is updated, the row is either gone (404) or changed (412).
func (c *PatchController[T, C, U, F, Q]) updateIfUnchanged(ctx context.Context, id, ifMatch string, cols map[string]any) (dtos.GResp[T], error) {
	// Step 1: the model must track UpdatedAt, and If-Match must name at least one strong tag of ours
	// (strong comparison, RFC 9110 section 13.1.1: weak tags never match)
	col := updatedAtColumn[T](c.GormConn)
	var times []any
	for _, tag := range strings.Split(ifMatch, ",") {
		tag = strings.TrimSpace(tag)
		if strings.HasPrefix(tag, "W/") {
			continue
		}
		if at, _, ok := httpx.ParseETag(tag); ok {
			times = append(times, at)
		}
	}
	if col == "" || len(times) == 0 {
		return preconditionFailed[T](ctx, ifMatch)
	}
	// Step 2: conditional UPDATE ... RETURNING
	result := new(T)
	res := c.GormConn.WithContext(ctx).Clauses(clause.Returning{}).Model(result).
		Where(models.Base{ID: id}).
		Where(clause.IN{Column: clause.Column{Name: col}, Values: times}).
		Updates(cols)
	if res.Error != nil {
		return dbFail[T](ctx, res.Error)
	}
	if res.RowsAffected > 0 {
		return dtos.SuccessOkCode(*result, respC.UpdateSuccess, res.RowsAffected), nil
	}
	// Step 3: nothing updated: tell "gone" from "changed"
	var n int64
	if err := c.GormConn.WithContext(ctx).Model(new(T)).Where(models.Base{ID: id}).Count(&n).Error; err != nil {
		return dbFail[T](ctx, err)
	}
	if n == 0 {
		return dbNoRows[T](respC.NoRecordsUpdated.Msg())
	}
	return preconditionFailed[T](ctx, ifMatch)
}

// preconditionFailed is the 412 answer to a stale If-Match. The GResp carries the status too:
// dtos.HumaReturnG builds the response error from it.
func preconditionFailed[T any](ctx context.Context, ifMatch string) (dtos.GResp[T], error) {
	err := httpx.CheckIfMatch(ctx, ifMatch, "")
	return dtos.GResp[T]{Status: http.StatusPreconditionFailed, Code: respC.FAIL, Error: err.Error()}, err
}

// entityTag is the strong ETag of v's UpdatedAt field ("" when v has none or it is unset). It is
// strong because GORM bumps UpdatedAt on every write through it; writes that bypass GORM must
// bump updated_at too, or clients holding an old tag will not notice the change.
func entityTag(v any) string {
	if t, ok := updatedAt(v); ok {
		return httpx.StrongETag(t, 0)
	}
	return ""
}

// updatedAt reads an UpdatedAt field of type time.Time or *time.Time (embedded fields included).
func updatedAt(v any) (time.Time, bool) {
	rv := reflect.Indirect(reflect.ValueOf(v))
	if rv.Kind() != reflect.Struct {
		return time.Time{}, false
	}
	f := rv.FieldByName("UpdatedAt")
	if !f.IsValid() {
		return time.Time{}, false
	}
	if f.Kind() == reflect.Pointer {
		if f.IsNil() {
			return time.Time{}, false
		}
		f = f.Elem()
	}
	t, ok := f.Interface().(time.Time)
	if !ok || t.IsZero() {
		return time.Time{}, false
	}
	return t, true
}

// updatedAtColumn is the database column of T's UpdatedAt field ("" when T has none).
func updatedAtColumn[T any](db *gorm.DB) string {
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(new(T)); err != nil || stmt.Schema == nil {
		return ""
	}
	if f := stmt.Schema.LookUpField("UpdatedAt"); f != nil {
		return f.DBName
	}
	return ""
}
