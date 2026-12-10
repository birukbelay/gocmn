package util

import "testing"

func TestGenerateRandomString(t *testing.T) {
	if GenerateRandomString(0) != "" || GenerateRandomString(-1) != "" {
		t.Fatal("expected empty")
	}
	a, b := GenerateRandomString(32), GenerateRandomString(32)
	if len(a) != 32 || a == b {
		t.Fatalf("bad output %q %q", a, b)
	}
	for _, c := range a {
		if !containsRune(characters, c) {
			t.Fatalf("unexpected char %q", c)
		}
	}
}

func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}
