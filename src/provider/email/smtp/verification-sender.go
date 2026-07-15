package smtp

import (
	"embed"

	"github.com/birukbelay/gocmn/src/provider/email"
)

// VerificationCodeData holds the data for the email template
type VerificationCodeData struct {
	Name string
	Code string
}

//=====================    Verification Code Related. ================

func NewVerificationCodeSender(host, port, pwd, from string, fs embed.FS) email.VerificationSender {
	return &SmtpSender{
		Host:     host,
		Port:     port,
		Password: pwd,
		From:     from,
		fs:       fs,
	}
}

// SendEmail sends an email using Gmail SMTP
func (sSender *SmtpSender) SendVerificationCode(to string, code string) error {

	f, err := sSender.fs.Open(email.VerificationCodeTemplate.S())
	if err != nil {
		panic(err)
	}
	verificationData := VerificationCodeData{
		Code: code,
		Name: "Mr",
	}
	body, err := email.ParseEmbededTemplate(f, verificationData)
	if err != nil {
		return err
	}

	emailFields := email.EmailFields{
		To:      to,
		From:    sSender.From,
		Subject: "Verify Your Email",
	}

	return sSender.SendEmailT(emailFields, body)
}
