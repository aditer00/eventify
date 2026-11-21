package mq

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// RegistrationCreatedEvent is the JSON contract emitted to the message broker
// and consumed asynchronously by notificationservice.
type RegistrationCreatedEvent struct {
	RegistrationID int64     `json:"registration_id"`
	EventID        int64     `json:"event_id"`
	EventTitle     string    `json:"event_title"`
	EventDate      time.Time `json:"event_date"`
	AttendeeName   string    `json:"attendee_name"`
	AttendeeEmail  string    `json:"attendee_email"`
	RegisteredAt   time.Time `json:"registered_at"`
}

// EventPublisher decouples HTTP handlers from a specific broker protocol
// so RabbitMQ can later be swapped for Kafka or Pub/Sub via a new adapter.
type EventPublisher interface {
	PublishRegistrationCreated(ctx context.Context, evt RegistrationCreatedEvent) error
	Close() error
}

func NewPublisher(ctx context.Context, brokerType, brokerURL, queueName string, logger *slog.Logger) (EventPublisher, error) {
	switch strings.ToLower(strings.TrimSpace(brokerType)) {
	case "rabbitmq":
		return NewRabbitMQPublisher(ctx, brokerURL, queueName, logger)
	default:
		return nil, fmt.Errorf("unsupported BROKER_TYPE %q (supported: rabbitmq)", brokerType)
	}
}
