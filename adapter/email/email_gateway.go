package email

import (
	"bytes"
	"fmt"
	"net/smtp"
	"raus-damit/config"
	"raus-damit/service"
	"strings"
)

type EmailGateway struct {
	config *config.Config
}

func NewEmailGateway(cfg *config.Config) *EmailGateway {
	return &EmailGateway{config: cfg}
}

func (gateway *EmailGateway) Notify(notification service.RubbishCollectionNotification) error {
	template, err := gateway.config.FindTemplateBy(string(notification.TemplateType))
	if err != nil {
		return fmt.Errorf("prepare email notification: %w", err)
	}
	content := template.ResolveContent(map[string]string{"events": notification.PrettyPrint()})

	var message bytes.Buffer
	message.WriteString("From: Raus Damit <" + gateway.config.Email.From + ">\r\n")
	message.WriteString("To: " + strings.Join(gateway.config.Email.Recepients, ",") + "\r\n")
	message.WriteString("Subject: " + template.Subject + "\r\n")
	message.WriteString("MIME-Version: 1.0\r\n")
	message.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	message.WriteString("Content-Transfer-Encoding: 7bit\r\n")
	message.WriteString("\r\n")
	message.WriteString(content)

	email := gateway.config.Email
	if err := smtp.SendMail(
		email.SMTPHost+":"+email.SMTPPort,
		smtp.PlainAuth("", email.From, email.Password, email.SMTPHost),
		email.From, email.Recepients, message.Bytes(),
	); err != nil {
		return fmt.Errorf("send email notification: %w", err)
	}
	return nil
}
