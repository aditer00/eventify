package mq

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type fakeAck struct {
	acked       bool
	nacked      bool
	nackRequeue bool
}

func (f *fakeAck) Ack(_ bool) error {
	f.acked = true
	return nil
}

func (f *fakeAck) Nack(_, requeue bool) error {
	f.nacked = true
	f.nackRequeue = requeue
	return nil
}

func TestNewConsumerUnsupportedBrokerType(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	_, err := NewConsumer(context.Background(), "pubsub", "projects/demo", "registration.created", logger)
	if err == nil {
		t.Fatal("expected error for unsupported broker type")
	}
	if !strings.Contains(err.Error(), "pubsub") {
		t.Errorf("expected error %q to mention pubsub", err.Error())
	}
}

func TestProcessDeliveryInvalidJSONNacksWithoutRequeue(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ack := &fakeAck{}

	called := false
	ProcessDelivery([]byte(`{bad-json`), ack, logger, func(_ context.Context, _ RegistrationCreatedEvent) error {
		called = true
		return nil
	})

	if called {
		t.Fatal("handler should not be invoked for malformed JSON")
	}
	if !ack.nacked || ack.nackRequeue {
		t.Fatalf("expected Nack(requeue=false), got nacked=%v requeue=%v", ack.nacked, ack.nackRequeue)
	}
}

func TestProcessDeliveryValidMessageFinishesInFlightAndAcks(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ack := &fakeAck{}
	payload := []byte(`{"registration_id":9,"event_id":2,"event_title":"Cloud Native Lab","attendee_name":"Siti","attendee_email":"siti@example.com"}`)

	var handledID int64
	ProcessDelivery(payload, ack, logger, func(ctx context.Context, evt RegistrationCreatedEvent) error {
		// Simulate in-flight work completing during shutdown drain.
		time.Sleep(25 * time.Millisecond)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		handledID = evt.RegistrationID
		return nil
	})

	if handledID != 9 {
		t.Fatalf("expected handled registration_id 9, got %d", handledID)
	}
	if !ack.acked || ack.nacked {
		t.Fatalf("expected Ack without Nack, got acked=%v nacked=%v", ack.acked, ack.nacked)
	}
}
