package generic

import (
	"context"

	"gorm.io/gorm"

	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/httpx"
)

// PatchController is IGenericController with a PATCH that honours
// httpx.Omittable fields. U must be a struct of httpx.Omittable[T] fields named
// like the model's fields (see httpx.PatchColumns):
//
//   - a field absent from the body is left untouched,
//   - an explicit value (false, 0, "") is written,
//   - an explicit null clears the column (NULL for pointer columns),
//   - a body that sets no known field is a 400 (code empty_patch).
type PatchController[T, C, U, F any, Q Queryable[F]] struct {
	*IGenericController[T, C, U, F, Q]
}

// NewPatchController builds a PatchController on db.
func NewPatchController[T, C, U, F any, Q Queryable[F]](db *gorm.DB) *PatchController[T, C, U, F, Q] {
	return &PatchController[T, C, U, F, Q]{NewGenericController[T, C, U, F, Q](db)}
}

// UpdateOneById overrides the embedded update with Omittable semantics.
func (c *PatchController[T, C, U, F, Q]) UpdateOneById(ctx context.Context, in *dtos.HumaReqBodyId[U]) (*dtos.HumaResponse[dtos.GResp[T]], error) {
	cols, err := httpx.PatchColumns(c.GormConn, new(T), in.Body)
	if err != nil {
		return nil, httpx.Err(ctx, err)
	}
	resp, err := DbUpdateOneById[T](c.GormConn, ctx, in.ID, cols, &Opt{})
	return dtos.HumaReturnG(resp, err)
}
