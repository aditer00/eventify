package mq

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type RabbitMQConsumer struct {
	conn      *amqp.Connection
	ch        *amqp.Channel
	queueName string
	logger    *slog.Logger
}

func NewRabbitMQConsumer(ctx context.Context, brokerURL, queueName string, logger *slog.Logger) (*RabbitMQConsumer, error) {
	var conn *amqp.Connection
	var lastErr error

	for attempt := 1; attempt <= 15; attempt++ {
		c, err := amqp.Dial(brokerURL)
		if err == nil {
			conn = c
			break
		}
		lastErr = err
		logger.Warn("waiting for rabbitmq backing service", "attempt", attempt, "error", err.Error())
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if conn == nil {
		return nil, fmt.Errorf("dial rabbitmq after retries: %w", lastErr)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open rabbitmq channel: %w", err)
	}

	if _, err := ch.QueueDeclare(queueName, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("declare queue %q: %w", queueName, err)
	}

	// Prefetch 1 ensures fair dispatch across horizontally scaled workers (12-Factor VIII).
	if err := ch.Qos(1, 0, false); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("set rabbitmq qos: %w", err)
	}

	return &RabbitMQConsumer{
		conn:      conn,
		ch:        ch,
		queueName: queueName,
		logger:    logger,
	}, nil
}

func (c *RabbitMQConsumer) Consume(ctx context.Context, handler func(context.Context, RegistrationCreatedEvent) error) error {
	hostname, _ := os.Hostname()
	consumerTag := fmt.Sprintf("notificationservice-%s-%d", hostname, time.Now().UnixNano())

	deliveries, err := c.ch.Consume(c.queueName, consumerTag, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("start consuming queue %q: %w", c.queueName, err)
	}

	c.logger.Info("consuming queue", "queue", c.queueName, "consumer_tag", consumerTag)

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("canceling rabbitmq consumer for graceful shutdown", "consumer_tag", consumerTag)
			_ = c.ch.Cancel(consumerTag, false)
			return nil

		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("rabbitmq delivery channel closed unexpectedly")
			}
			ProcessDelivery(d.Body, d, c.logger, handler)
		}
	}
}

func (c *RabbitMQConsumer) Close() error {
	var firstErr error
	if c.ch != nil {
		if err := c.ch.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if c.conn != nil {
		if err := c.conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
