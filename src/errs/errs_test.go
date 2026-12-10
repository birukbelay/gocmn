package errs

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestErrorBasics(t *testing.T) {
	cause := errors.New("db down")
	e := Unavailable("db_down", "try later").Wrap(cause).WithField("f", "bad").WithRetryAfter(2 * time.Second)
	wrapped := fmt.Errorf("ctx: %w", e)

	if got, ok := From(wrapped); !ok || got != e {
		t.Fatal("From should find the error through wrapping")
	}
	if KindOf(wrapped) != KindUnavailable || CodeOf(wrapped) != "db_down" {
		t.Fatal("kind/code mismatch")
	}
	if !errors.Is(wrapped, cause) {
		t.Fatal("cause should be reachable")
	}
	if e.Fields["f"] != "bad" || e.RetryAfter != 2*time.Second {
		t.Fatal("fields/retry lost")
	}
	if KindOf(errors.New("x")) != KindInternal || CodeOf(errors.New("x")) != "internal_error" {
		t.Fatal("foreign errors default to internal")
	}
	if KindNotFound.String() != "not_found" || KindInternal.String() != "internal" {
		t.Fatal("Kind.String")
	}
}
