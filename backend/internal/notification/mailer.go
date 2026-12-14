// Package notification delivers in-app and email notifications (Notifier) and serves the
// signed-in user's notification list. The SMTP mailer is also used by password reset.
package notification

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
	"time"
)

type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// SMTPMailer sends plain-text mail without auth — intended for a local catcher such as Mailpit.
type SMTPMailer struct {
	Addr string // host:port
	From string
	// Optional login (e.g. Amazon SES SMTP). SendMail upgrades to TLS with STARTTLS when the
	// server offers it, and PlainAuth refuses to send the password over plain text.
	Username string
	Password string
}

func (m SMTPMailer) Send(ctx context.Context, to, subject, body string) error {
	if strings.ContainsAny(to+subject, "\r\n") {
		return fmt.Errorf("invalid header value")
	}
	msg := strings.Join([]string{
		"From: " + m.From,
		"To: " + to,
		"Subject: " + subject,
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")
	fromAddr := m.From
	if i := strings.LastIndex(fromAddr, "<"); i >= 0 {
		fromAddr = strings.TrimSuffix(fromAddr[i+1:], ">")
	}
	done := make(chan error, 1)
	var auth smtp.Auth
	if m.Username != "" {
		host, _, _ := strings.Cut(m.Addr, ":")
		auth = smtp.PlainAuth("", m.Username, m.Password, host)
	}
	go func() { done <- smtp.SendMail(m.Addr, auth, fromAddr, []string{to}, []byte(msg)) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// AsyncMailer sends in the background so slow SMTP never delays an HTTP response.
// Failures are logged (e.g. when no local mail catcher is running).
type AsyncMailer struct{ Next Mailer }

func (a AsyncMailer) Send(_ context.Context, to, subject, body string) error {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := a.Next.Send(ctx, to, subject, body); err != nil {
			slog.Warn("email not sent", "to", to, "subject", subject, "err", err)
			return
		}
		slog.Info("email sent", "to", to, "subject", subject)
	}()
	return nil
}
