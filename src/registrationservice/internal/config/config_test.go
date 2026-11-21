package config

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLoadServeRequiresEnvVars(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("BROKER_URL", "")
	t.Setenv("JWT_SECRET", "")

	_, err := Load("serve")
	if err == nil {
		t.Fatal("expected error when required env vars are missing, got nil")
	}
	for _, key := range []string{"DATABASE_URL", "BROKER_URL", "JWT_SECRET"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("expected error %q to mention %s", err.Error(), key)
		}
	}
}

func TestLoadServeSuccess(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/eventify")
	t.Setenv("BROKER_URL", "amqp://user:pass@localhost:5672/")
	t.Setenv("JWT_SECRET", "super-secret-value")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("PORT", "")
	t.Setenv("BROKER_TYPE", "")
	t.Setenv("BROKER_QUEUE", "")

	cfg, err := Load("serve")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected default port 8080, got %q", cfg.Port)
	}
	if cfg.BrokerType != "rabbitmq" {
		t.Errorf("expected default broker type rabbitmq, got %q", cfg.BrokerType)
	}
	if cfg.BrokerQueue != "registration.created" {
		t.Errorf("expected default queue registration.created, got %q", cfg.BrokerQueue)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("expected debug log level, got %v", cfg.LogLevel)
	}
}

func TestLoadSeedAdminRequiresCredentials(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/eventify")
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")

	_, err := Load("seed-admin")
	if err == nil {
		t.Fatal("expected error when admin seed credentials are missing")
	}
	for _, key := range []string{"ADMIN_EMAIL", "ADMIN_PASSWORD"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("expected error %q to mention %s", err.Error(), key)
		}
	}
}

func TestLoadMigrateOnlyRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/eventify")
	t.Setenv("BROKER_URL", "")
	t.Setenv("JWT_SECRET", "")

	if _, err := Load("migrate"); err != nil {
		t.Fatalf("expected migrate mode to succeed with only DATABASE_URL, got %v", err)
	}
}
