package httpx

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/birukbelay/gocmn/src/errs"
)

// Omittable is a PATCH field with three states: absent (leave the column
// alone), present-and-null (clear it) and present-with-value (write it, even
// false, 0 or "").
//
// It follows the huma docs' OmittableNullable pattern: the schema is T's,
// marked nullable, so the OpenAPI document and validation stay T's.
type Omittable[T any] struct {
	Sent  bool
	Null  bool
	Value T
}

// UnmarshalJSON records that the field was present, and whether it was null.
func (o *Omittable[T]) UnmarshalJSON(b []byte) error {
	o.Sent = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	o.Null = false
	return json.Unmarshal(b, &o.Value)
}

// MarshalJSON writes the value, or null when absent or null.
func (o Omittable[T]) MarshalJSON() ([]byte, error) {
	if !o.Sent || o.Null {
		return []byte("null"), nil
	}
	return json.Marshal(o.Value)
}

// Schema is T's schema, nullable.
func (o Omittable[T]) Schema(r huma.Registry) *huma.Schema {
	s := r.Schema(reflect.TypeOf(o.Value), true, "")
	if s.Ref != "" {
		// A referenced schema cannot carry nullable itself; wrap it.
		return &huma.Schema{OneOf: []*huma.Schema{s, {Type: "null"}}}
	}
	cp := *s
	cp.Nullable = true
	return &cp
}

// Present reports a value was supplied (not absent, not null).
func (o Omittable[T]) Present() bool { return o.Sent && !o.Null }

// Cleared reports the caller sent an explicit null: "clear this".
func (o Omittable[T]) Cleared() bool { return o.Sent && o.Null }

// Ptr is the pointer form: nil when absent or null.
func (o Omittable[T]) Ptr() *T {
	if !o.Present() {
		return nil
	}
	v := o.Value
	return &v
}

// Nullable is an alias of Omittable.
type Nullable[T any] = Omittable[T]

// patchField lets PatchColumns read an Omittable of any T.
type patchField interface {
	patchState() (sent, null bool, value any)
}

func (o Omittable[T]) patchState() (bool, bool, any) { return o.Sent, o.Null, o.Value }

var schemaCache sync.Map

// ErrEmptyPatch is returned by PatchColumns callers when no field was sent.
var ErrEmptyPatch = errs.Invalid("empty_patch", "Send at least one field to update.")

// PatchColumns turns a PATCH body (a struct of Omittable fields) into the column
// map for gorm's Updates. Fields are matched to model's columns by Go field name.
// Absent fields are skipped; an explicit null becomes NULL for pointer columns
// and the zero value for the rest. It returns ErrEmptyPatch (a 400) when no
// field was sent.
func PatchColumns(db *gorm.DB, model, body any) (map[string]any, error) {
	sch, err := schema.Parse(model, &schemaCache, db.NamingStrategy)
	if err != nil {
		return nil, err
	}
	rv := reflect.Indirect(reflect.ValueOf(body))
	rt := rv.Type()
	out := map[string]any{}
	for i := 0; i < rt.NumField(); i++ {
		if !rt.Field(i).IsExported() {
			continue
		}
		pf, ok := rv.Field(i).Interface().(patchField)
		if !ok {
			continue
		}
		sent, null, val := pf.patchState()
		if !sent {
			continue
		}
		name := rt.Field(i).Name
		f := sch.LookUpField(name)
		if f == nil {
			f = sch.LookUpField(db.NamingStrategy.ColumnName("", name))
		}
		if f == nil || f.DBName == "" {
			continue
		}
		if null && f.FieldType.Kind() == reflect.Ptr {
			val = nil
		}
		out[f.DBName] = val
	}
	if len(out) == 0 {
		return nil, ErrEmptyPatch
	}
	return out, nil
}
