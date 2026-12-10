package smtp

import (
	"net/smtp"

	"github.com/birukbelay/gocmn/src/provider/email"
)

// SendEmailT sends an HTML email over SMTP. Header values are stripped of
// CR/LF and the subject is RFC 2047 encoded.
func (sSender *SmtpSender) SendEmailT(fields email.EmailFields, body string) error {
	from := sanitizeHeader(fields.From)
	to := sanitizeHeader(fields.To)
	auth := smtp.PlainAuth("", from, sSender.Password, sSender.Host)
	msg := buildMessage(from, to, fields.Subject, body)
	return sendMail(sSender.Host, sSender.Port, auth, from, []string{to}, msg)
}
