package auth

import (
	"context"
	"log/slog"
)

// Message is an outbound transactional email.
type Message struct {
	To      string
	Subject string
	Text    string
}

// Sender delivers transactional email. Projects plug SMTP, Resend or similar;
// LogSender is the default so auth works before email is configured.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// LogSender writes the message to the logger. Verification and reset links are
// visible in the logs, which is enough for local development.
type LogSender struct {
	Log *slog.Logger
}

// Send implements Sender.
func (s LogSender) Send(_ context.Context, msg Message) error {
	log := s.Log
	if log == nil {
		log = slog.Default()
	}
	log.Info("auth email", "to", msg.To, "subject", msg.Subject, "body", msg.Text)
	return nil
}
