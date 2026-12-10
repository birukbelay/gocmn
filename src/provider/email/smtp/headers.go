package smtp

import (
	"bytes"
	"crypto/tls"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// DialTimeout bounds connecting to, and talking with, the SMTP server.
const DialTimeout = 15 * time.Second

// sanitizeHeader removes CR and LF (and NUL) so a value can never inject
// extra headers or recipients.
func sanitizeHeader(v string) string {
	return strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(v)
}

// encodeSubject strips CR/LF and RFC 2047 Q-encodes non-ASCII subjects.
func encodeSubject(s string) string {
	return mime.QEncoding.Encode("utf-8", sanitizeHeader(s))
}

// buildMessage assembles a sanitized HTML message.
func buildMessage(from, to, subject, body string) []byte {
	var msg bytes.Buffer
	for _, h := range [][2]string{
		{"From", sanitizeHeader(from)},
		{"To", sanitizeHeader(to)},
		{"Subject", encodeSubject(subject)},
		{"MIME-Version", "1.0"},
		{"Content-Type", `text/html; charset="utf-8"`},
	} {
		msg.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	msg.WriteString("\r\n")
	msg.WriteString(body)
	return msg.Bytes()
}

func sanitizeAll(in []string) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = sanitizeHeader(v)
	}
	return out
}

// dial connects with a timeout and applies a deadline to the whole session.
func dial(host, port string) (*smtp.Client, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), DialTimeout)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(4 * DialTimeout))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

// sendMail is smtp.SendMail with a dial timeout.
func sendMail(host, port string, auth smtp.Auth, from string, to []string, msg []byte) error {
	c, err := dial(host, port)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err = c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if auth != nil {
		if ok, _ := c.Extension("AUTH"); ok {
			if err = c.Auth(auth); err != nil {
				return err
			}
		}
	}
	if err = c.Mail(from); err != nil {
		return err
	}
	for _, a := range to {
		if err = c.Rcpt(a); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write(msg); err != nil {
		w.Close()
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
