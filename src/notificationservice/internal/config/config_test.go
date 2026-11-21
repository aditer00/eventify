package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadRequiresEnvVars(t *testing.T) {
	t.Setenv("BROKER_URL", "")
	t.Setenv("SMTP_HOST", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error when required env vars are missing")
	}
	for _, key := range []string{"BROKER_URL", "SMTP_HOST"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("expected error %q to mention %s", err.Error(), key)
		}
	}
}

func TestLoadParsesSimulatedDelay(t *testing.T) {
	t.Setenv("BROKER_URL", "amqp://user:pass@rabbitmq:5672/")
	t.Setenv("SMTP_HOST", "mailpit")
	t.Setenv("WORKER_SIMULATED_DELAY", "1500ms")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.SimulatedDelay != 1500*time.Millisecond {
		t.Errorf("expected 1500ms, got %v", cfg.SimulatedDelay)
	}
}

func TestLoadRejectsInvalidSimulatedDelay(t *testing.T) {
	t.Setenv("BROKER_URL", "amqp://user:pass@rabbitmq:5672/")
	t.Setenv("SMTP_HOST", "mailpit")
	t.Setenv("WORKER_SIMULATED_DELAY", "not-a-duration")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid WORKER_SIMULATED_DELAY")
	}
}
