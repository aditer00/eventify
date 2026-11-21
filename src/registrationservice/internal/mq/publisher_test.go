package mq

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestNewPublisherUnsupportedBrokerType(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	_, err := NewPublisher(context.Background(), "kafka", "kafka:9092", "registration.created", logger)
	if err == nil {
		t.Fatal("expected error for unsupported broker type")
	}
	if !strings.Contains(err.Error(), "kafka") {
		t.Errorf("expected error %q to mention kafka", err.Error())
	}
}
