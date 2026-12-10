package dtos

import (
	"reflect"
	"strconv"

	"github.com/birukbelay/gocmn/src/httpx"
)

// WithLocation sets the Location header of a created resource on r:
// basePath + "/" + the body's ID field (a string or fmt-able ID). It does
// nothing when r is nil, the status is not 201, or the item has no ID. Call it
// on the result of a create handler; SetupAuthCrudRoutes does so for you.
func WithLocation[T any](r *HumaResponse[GResp[T]], basePath string) *HumaResponse[GResp[T]] {
	if r == nil || r.Status != 201 {
		return r
	}
	v := reflect.Indirect(reflect.ValueOf(r.Body.Body))
	if v.Kind() != reflect.Struct {
		return r
	}
	f := v.FieldByName("ID")
	if !f.IsValid() {
		return r
	}
	switch f.Kind() {
	case reflect.String:
		if f.String() != "" {
			r.Location = httpx.Location(basePath, f.String())
		}
	case reflect.Uint, reflect.Uint32, reflect.Uint64, reflect.Int, reflect.Int32, reflect.Int64:
		if !f.IsZero() {
			r.Location = httpx.Location(basePath, toStr(f))
		}
	}
	return r
}

func toStr(f reflect.Value) string {
	if f.CanInt() {
		return strconv.FormatInt(f.Int(), 10)
	}
	return strconv.FormatUint(f.Uint(), 10)
}
