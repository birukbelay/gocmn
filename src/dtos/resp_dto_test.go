package dtos

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birukbelay/gocmn/src/resp_const"
)

// TestMetadataNilVersusZero: unset int/bool metadata is left out of the JSON, a set 0 / false is sent.
func TestMetadataNilVersusZero(t *testing.T) {
	enc := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	// Step 1: a bare envelope sends only the body
	if got := enc(GResp[int]{Body: 1}); got != `{"body":1}` {
		t.Fatalf("bare GResp: %s", got)
	}

	// Step 2: a write that touched no row still says so
	got := enc(SuccessOkCode(1, resp_const.Success, 0))
	if !strings.Contains(got, `"rows_affected":0`) {
		t.Fatalf("rows_affected 0 must be sent: %s", got)
	}

	// Step 3: an empty last page sends count 0 and has_more false; has_prev was not computed, so it is absent
	got = enc(ReturnOffsetPaginatedS([]int{}, 0, false, 0))
	for _, want := range []string{`"body":[]`, `"count":0`, `"has_more":false`, `"rows_affected":0`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "has_prev") {
		t.Fatalf("has_prev was not set and must be absent: %s", got)
	}

	// Step 4: cursor pages carry both directions as set values
	got = enc(ReturnCursorPaginatedS([]int{1}, CursorStruct{HasMore: true, HasPrev: false}, 5, 1))
	for _, want := range []string{`"has_more":true`, `"has_prev":false`, `"count":5`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
}
