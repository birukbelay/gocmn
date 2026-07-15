package smtp

import (
	"embed"

	"github.com/birukbelay/gocmn/src/provider/email"
)

func NewSingleSmtpSender(host, port, pwd, from string, fs embed.FS) email.SingleEmailSender {
	return &SmtpSender{
		Host:     host,
		Port:     port,
		Password: pwd,
		From:     from,
	}
}

// func NewSenderWithBulk(host, port, pwd, from string, fs embed.FS) email.EmailSenderWithBulk {
// 	return &SmtpSender{
// 		Host:     host,
// 		Port:     port,
// 		Password: pwd,
// 		From:     from,
// 	}
// }

func NewAllSmtpSender(host, port, pwd, from string, fs embed.FS) email.AllEmailSender {
	return &SmtpSender{
		Host:     host,
		Port:     port,
		Password: pwd,
		From:     from,
	}
}

// SendEmail accepths template path & parses it and sends it as email
func (sSender *SmtpSender) SendEmail(to, subject string, templatePath email.EmailTemplates, templateStruct any) error {

	f, err := sSender.fs.Open(templatePath.S())
	if err != nil {
		panic(err)
	}

	body, err := email.ParseEmbededTemplate(f, templateStruct)
	if err != nil {
		return err
	}

	emailFields := email.EmailFields{
		To:      to,
		From:    sSender.From,
		Subject: subject,
	}

	return sSender.SendEmailT(emailFields, body)
}

// SendOneEmailToBulk sends an email to multiple recipients using BCC (recipients can't see each other)
func (sSender *SmtpSender) SendOneEmailToBulk(to []string, subject string, templateName email.EmailTemplates, templateStruct any) error {

	f, err := sSender.fs.Open(templateName.S())
	if err != nil {
		return err
	}

	body, err := email.ParseEmbededTemplate(f, templateStruct)
	if err != nil {
		return err
	}

	return sSender.SendOneEmailToBulkWithBCC(sSender.From, to, subject, body)
}

// SendOneEmailToBulkWithConnection sends emails to multiple recipients using a single connection (most efficient and private)
func (sSender *SmtpSender) SendBatchEmailWithOneTemplate(toEmails []email.BulkEmailFields, templateName email.EmailTemplates) error {
	if len(toEmails) == 0 {
		return nil
	}
	f, err := sSender.fs.Open(templateName.S())
	if err != nil {
		return err
	}

	fields := make([]email.EmailFields, len(toEmails))
	for i, toEmail := range toEmails {
		body, err := email.ParseEmbededTemplate(f, toEmail.TemplateStruct)
		if err != nil {
			return err
		}
		fields[i] = email.EmailFields{
			From:    sSender.From,
			To:      toEmail.To,
			Subject: toEmail.Subject,
			Body:    body,
		}
	}
	return sSender.SendMultipleEmailsWithBody(fields)
}
func (sSender *SmtpSender) SendBatchEmail(toEmails []email.BulkEmailFields) error {
	if len(toEmails) == 0 {
		return nil
	}

	fields := make([]email.EmailFields, len(toEmails))
	for i, toEmail := range toEmails {
		f, err := sSender.fs.Open(toEmail.TemplateName.S())
		if err != nil {
			return err
		}
		body, err := email.ParseEmbededTemplate(f, toEmail.TemplateStruct)
		if err != nil {
			return err
		}
		fields[i] = email.EmailFields{
			From:    sSender.From,
			To:      toEmail.To,
			Subject: toEmail.Subject,
			Body:    body,
		}
	}
	return sSender.SendMultipleEmailsWithBody(fields)
}
