package upload

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type memFile struct{ *bytes.Reader }

func (memFile) Close() error { return nil }
func (m memFile) ReadAt(p []byte, off int64) (int, error) {
	return m.Reader.ReadAt(p, off)
}

func TestSafeJoin(t *testing.T) {
	base := filepath.Join(os.TempDir(), "root")
	ok := []string{"a.png", "sub/a.png", "a..b.png", "./x"}
	for _, n := range ok {
		got, err := SafeJoin(base, n)
		if err != nil || got[:len(base)] != base {
			t.Errorf("%q: %v %q", n, err, got)
		}
	}
	bad := []string{"../x", "a/../../x", "/etc/passwd", "..", "a\x00b", `..\x`, "sub/.."}
	for _, n := range bad {
		if _, err := SafeJoin(base, n); !errors.Is(err, ErrPathEscape) {
			t.Errorf("%q should be rejected, got %v", n, err)
		}
	}
}

func TestGetFileInfoSniffing(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20)...)
	cases := []struct {
		name    string
		data    []byte
		wantErr bool
		typ     string
	}{
		{"png", png, false, "image/png"},
		{"short text", []byte("hi"), false, "text/plain"},
		{"html", []byte("<html><body>x</body></html>"), true, ""},
		{"svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`), true, ""},
		{"empty", nil, true, ""},
	}
	for _, c := range cases {
		r, err := GetFileInfo(memFile{bytes.NewReader(c.data)})
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err=%v", c.name, err)
			continue
		}
		if !c.wantErr && r.Body.FileType != c.typ {
			t.Errorf("%s: type %q", c.name, r.Body.FileType)
		}
	}
	AllowContentTypes("image/svg+xml")
	defer DisallowContentTypes("image/svg+xml")
	if _, err := GetFileInfo(memFile{bytes.NewReader([]byte("<svg></svg>"))}); err != nil {
		t.Errorf("svg opt-in: %v", err)
	}
}

func TestGetFileInfoRewindsAndLimits(t *testing.T) {
	f := memFile{bytes.NewReader(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...))}
	if _, err := GetFileInfo(f); err != nil {
		t.Fatal(err)
	}
	if f.Len() != 108 {
		t.Fatalf("not rewound: %d", f.Len())
	}
	big := memFile{bytes.NewReader(make([]byte, 11*1024*1024))}
	if _, err := GetFileInfo(big); err == nil {
		t.Fatal("oversize should fail")
	}
}

func TestContentTypeDefaultsAndStrict(t *testing.T) {
	if !IsContentTypeAllowed("application/octet-stream") || !IsContentTypeAllowed("application/zip") {
		t.Fatal("non-active types must be allowed by default")
	}
	for _, ct := range []string{"text/html", "image/svg+xml", "text/xml", "application/javascript"} {
		if IsContentTypeAllowed(ct) {
			t.Fatalf("%s must be blocked by default", ct)
		}
	}
	StrictContentTypes("image/png")
	defer func() { allowMu.Lock(); strictTypes = false; allowedTypes = map[string]bool{}; allowMu.Unlock() }()
	if !IsContentTypeAllowed("image/png") || IsContentTypeAllowed("application/zip") {
		t.Fatal("strict mode must only allow listed types")
	}
}
