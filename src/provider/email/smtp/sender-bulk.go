package smtp

import (
	"crypto/tls"
	"net/smtp"

	"github.com/birukbelay/gocmn/src/provider/email"
)

// SendOneEmailToBulkWithBCC sends the same email to multiple recipients using BCC (recipients can't see each other)
// but this can only send one email body for all recipients
func (sSender *SmtpSender) SendOneEmailToBulkWithBCC(fromEmail string, toEmails []string, subject string, body string) error {
	if len(toEmails) == 0 {
		return nil
	}

	// Set up SMTP server configuration
	auth := smtp.PlainAuth("", fromEmail, sSender.Password, sSender.Host)

	fromEmail = sanitizeHeader(fromEmail)
	// To is the sender (recipients are BCC) to avoid an empty To field
	msg := buildMessage(fromEmail, fromEmail, subject, body)
	return sendMail(sSender.Host, sSender.Port, auth, fromEmail, sanitizeAll(toEmails), msg)
}

// SendMultipleEmails sends emails to multiple recipients using a single SMTP connection
//this can send individual body to each recipient, and can define different recipient's

func (sSender *SmtpSender) SendMultipleEmailsWithBody(emailFields []email.EmailFields) error {
	if len(emailFields) == 0 {
		return nil
	}

	// Set up SMTP server configuration
	auth := smtp.PlainAuth("", sSender.From, sSender.Password, sSender.Host)

	// Establish connection to SMTP server
	client, err := dial(sSender.Host, sSender.Port)
	if err != nil {
		return err
	}
	defer client.Close()

	// Start TLS if available
	if ok, _ := client.Extension("STARTTLS"); ok {
		config := &tls.Config{ServerName: sSender.Host}
		if err = client.StartTLS(config); err != nil {
			return err
		}
	}

	// Authenticate
	if err = client.Auth(auth); err != nil {
		return err
	}

	// Send emails using the same connection
	for _, fields := range emailFields {
		// Set sender
		if err = client.Mail(sanitizeHeader(fields.From)); err != nil {
			return err
		}

		// Set recipient
		if err = client.Rcpt(sanitizeHeader(fields.To)); err != nil {
			return err
		}

		// Get data writer
		writer, err := client.Data()
		if err != nil {
			return err
		}

		msg := buildMessage(fields.From, fields.To, fields.Subject, fields.Body)

		// Write message and close
		if _, err = writer.Write(msg); err != nil {
			writer.Close()
			return err
		}
		if err = writer.Close(); err != nil {
			return err
		}

		// Reset for next email
		if err = client.Reset(); err != nil {
			return err
		}
	}

	// Quit the connection
	return client.Quit()
}

// SendOneEmailToBulkWithConnection sends emails to multiple recipients using a single connection (most efficient and private)
func (sSender *SmtpSender) SendOneEmailToBulkWithConnection(fromEmail string, toEmails []string, subject string, body string) error {
	if len(toEmails) == 0 {
		return nil
	}

	fields := make([]email.EmailFields, len(toEmails))
	for i, toEmail := range toEmails {
		fields[i] = email.EmailFields{
			From:    fromEmail,
			To:      toEmail,
			Subject: subject,
			Body:    body,
		}
	}
	return sSender.SendMultipleEmailsWithBody(fields)
}
