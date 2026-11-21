package mailer

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"time"

	"github.com/aditya/eventify/src/notificationservice/internal/mq"
)

type Mailer interface {
	SendRegistrationConfirmation(ctx context.Context, evt mq.RegistrationCreatedEvent) error
}

type SMTPMailer struct {
	host string
	port string
	from string
}

func NewSMTPMailer(host, port, from string) *SMTPMailer {
	return &SMTPMailer{
		host: host,
		port: port,
		from: from,
	}
}

func BuildConfirmationMessage(from string, evt mq.RegistrationCreatedEvent) []byte {
	eventDate := evt.EventDate.UTC().Format(time.RFC1123)
	subject := fmt.Sprintf("Registration Confirmed: %s (#%d)", evt.EventTitle, evt.RegistrationID)
	body := fmt.Sprintf(
		"Hello %s,\r\n\r\nYour registration has been confirmed.\r\n\r\n"+
			"Event: %s\r\n"+
			"Date (UTC): %s\r\n"+
			"Registration ID: #%d\r\n\r\n"+
			"See you there!\r\nEventify\r\n",
		evt.AttendeeName,
		evt.EventTitle,
		eventDate,
		evt.RegistrationID,
	)

	raw := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"utf-8\"\r\n\r\n%s",
		from,
		evt.AttendeeEmail,
		subject,
		body,
	)
	return []byte(raw)
}

func (m *SMTPMailer) SendRegistrationConfirmation(_ context.Context, evt mq.RegistrationCreatedEvent) error {
	addr := net.JoinHostPort(m.host, m.port)
	msg := BuildConfirmationMessage(m.from, evt)
	if err := smtp.SendMail(addr, nil, m.from, []string{evt.AttendeeEmail}, msg); err != nil {
		return fmt.Errorf("send smtp email via %s: %w", addr, err)
	}
	return nil
}
