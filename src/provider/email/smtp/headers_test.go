package smtp

import (
	"net/mail"
	"strings"
	"testing"
)

func TestBuildMessageSanitizes(t *testing.T) {
	raw := buildMessage("a@x.com\r\nBcc: evil@x.com", "b@x.com\nX-Inj: 1", "Hi\r\nBcc: evil@x.com", "body")
	m, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"Bcc", "X-Inj"} {
		if m.Header.Get(h) != "" {
			t.Fatalf("header %s injected", h)
		}
	}
	if !strings.Contains(m.Header.Get("Subject"), "Hi") {
		t.Fatal("subject lost")
	}
}

func TestEncodeSubject(t *testing.T) {
	got := encodeSubject("Héllo ✓")
	if !strings.HasPrefix(got, "=?utf-8?q?") {
		t.Fatalf("not encoded: %s", got)
	}
	if encodeSubject("plain") != "plain" {
		t.Fatal("ascii changed")
	}
}
