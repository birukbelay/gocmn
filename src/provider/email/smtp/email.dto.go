package smtp

import (
	"embed"
)

type SmtpSender struct {
	Host     string
	Port     string
	Password string
	From     string
	fs       embed.FS
}

func NewSmtp(host, port, pwd, from string, fs embed.FS) *SmtpSender {
	return &SmtpSender{
		Host:     host,
		Port:     port,
		Password: pwd,
		From:     from,
		fs:       fs,
	}
}
