package mailer

import (
	"strings"
	"testing"
	"time"

	"github.com/aditya/eventify/src/notificationservice/internal/mq"
)

func TestBuildConfirmationMessageContainsEventAndRegistrationID(t *testing.T) {
	evt := mq.RegistrationCreatedEvent{
		RegistrationID: 77,
		EventID:        3,
		EventTitle:     "12-Factor DevOps Summit",
		EventDate:      time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC),
		AttendeeName:   "Budi",
		AttendeeEmail:  "budi@example.com",
	}

	raw := string(BuildConfirmationMessage("no-reply@eventify.local", evt))
	for _, want := range []string{
		"From: no-reply@eventify.local",
		"To: budi@example.com",
		"12-Factor DevOps Summit",
		"#77",
		"Hello Budi",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("expected email message to contain %q, got:\n%s", want, raw)
		}
	}
}
