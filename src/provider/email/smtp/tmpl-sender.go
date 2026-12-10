package smtp

import "github.com/birukbelay/gocmn/src/provider/email"

// SendEmailTmpl renders the template at fields.HtmlPath with templateStruct and sends it.
func (sSender *SmtpSender) SendEmailTmpl(fields email.EmailFields, templateStruct any) error {
	body, err := email.ParseEmailTemplate(fields.HtmlPath, templateStruct)
	if err != nil {
		return err
	}
	return sSender.SendEmailT(fields, body)
}
