package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// RegistrationCreatedEvent matches the JSON contract emitted by registrationservice.
type RegistrationCreatedEvent struct {
	RegistrationID int64     `json:"registration_id"`
	EventID        int64     `json:"event_id"`
	EventTitle     string    `json:"event_title"`
	EventDate      time.Time `json:"event_date"`
	AttendeeName   string    `json:"attendee_name"`
	AttendeeEmail  string    `json:"attendee_email"`
	RegisteredAt   time.Time `json:"registered_at"`
}

// EventConsumer decouples worker processing from a specific broker protocol
// so RabbitMQ can be swapped for Kafka or Pub/Sub via a new adapter.
type EventConsumer interface {
	Consume(ctx context.Context, handler func(context.Context, RegistrationCreatedEvent) error) error
	Close() error
}

type Acknowledger interface {
	Ack(multiple bool) error
	Nack(multiple, requeue bool) error
}

func NewConsumer(ctx context.Context, brokerType, brokerURL, queueName string, logger *slog.Logger) (EventConsumer, error) {
	switch strings.ToLower(strings.TrimSpace(brokerType)) {
	case "rabbitmq":
		return NewRabbitMQConsumer(ctx, brokerURL, queueName, logger)
	default:
		return nil, fmt.Errorf("unsupported BROKER_TYPE %q (supported: rabbitmq)", brokerType)
	}
}

// ProcessDelivery parses a raw broker message, invokes the handler, and acks/nacks deterministically:
// - Malformed JSON is nacked with requeue=false to avoid poison-message loops.
// - Handler errors are nacked with requeue=true for transient retries.
// - Successful handling is acked even if shutdown started mid-flight (12-Factor IX).
func ProcessDelivery(
	body []byte,
	ack Acknowledger,
	logger *slog.Logger,
	handler func(context.Context, RegistrationCreatedEvent) error,
) {
	var evt RegistrationCreatedEvent
	if err := json.Unmarshal(body, &evt); err != nil {
		logger.Error("discarding malformed message payload", "error", err.Error())
		if nackErr := ack.Nack(false, false); nackErr != nil {
			logger.Error("failed to nack malformed message", "error", nackErr.Error())
		}
		return
	}

	// Use a bounded non-cancelled context so an in-flight job finishes cleanly on SIGTERM.
	jobCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := handler(jobCtx, evt); err != nil {
		logger.Error("failed to process registration notification, requeuing",
			"registration_id", evt.RegistrationID,
			"email", evt.AttendeeEmail,
			"error", err.Error(),
		)
		if nackErr := ack.Nack(false, true); nackErr != nil {
			logger.Error("failed to nack failed message", "error", nackErr.Error())
		}
		return
	}

	if err := ack.Ack(false); err != nil {
		logger.Error("failed to ack processed message",
			"registration_id", evt.RegistrationID,
			"error", err.Error(),
		)
	}
}
