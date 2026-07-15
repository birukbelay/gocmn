package email

type EmailFields struct {
	To       string
	HtmlPath string
	Subject  string
	From     string
	//used on batch sending
	Body string
}

type BulkEmailFields struct {
	To       string
	HtmlPath string
	Subject  string
	//used on batch sending
	TemplateStruct any
	TemplateName   EmailTemplates
}
type OldEmailSender interface {
	SendEmail(to, subject string, templateName EmailTemplates, templateStruct any) error
	SendOneEmailToBulk(to []string, subject string, templatePath EmailTemplates, templateStruct any) error
}
type SingleEmailSender interface {
	SendEmail(to, subject string, templatePath EmailTemplates, templateStruct any) error
	SendEmailTmpl(fields EmailFields, templateStruct any) error
}

type BulkEmailSender interface {
	SendOneEmailToBulk(to []string, subject string, templatePath EmailTemplates, templateStruct any) error
	SendBatchEmail(toEmails []BulkEmailFields) error
	SendMultipleEmailsWithBody(emailFields []EmailFields) error
}

type AllEmailSender interface {
	SingleEmailSender
	BulkEmailSender
}

type VerificationSender interface {
	SendVerificationCode(to string, code string) error
}

type EmailTemplates string

const (
	VerificationCodeTemplate = EmailTemplates("verification_code.html")
	UserInvitationTemplate   = EmailTemplates("user_invitation.html")
)

func (t EmailTemplates) S() string {
	return string(t)
}
