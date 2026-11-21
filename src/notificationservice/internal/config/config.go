package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"
)

type Config struct {
	AppEnv         string
	LogLevel       slog.Level
	BrokerType     string
	BrokerURL      string
	BrokerQueue    string
	SMTPHost       string
	SMTPPort       string
	SMTPFrom       string
	HealthPort     string
	SimulatedDelay time.Duration
}

// Load parses and validates worker configuration strictly from env vars (12-Factor III).
func Load() (Config, error) {
	cfg := Config{
		AppEnv:      getEnvOrDefault("APP_ENV", "development"),
		LogLevel:    parseLogLevel(getEnvOrDefault("LOG_LEVEL", "info")),
		BrokerType:  strings.ToLower(getEnvOrDefault("BROKER_TYPE", "rabbitmq")),
		BrokerURL:   strings.TrimSpace(os.Getenv("BROKER_URL")),
		BrokerQueue: getEnvOrDefault("BROKER_QUEUE", "registration.created"),
		SMTPHost:    strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:    getEnvOrDefault("SMTP_PORT", "1025"),
		SMTPFrom:    getEnvOrDefault("SMTP_FROM", "no-reply@eventify.local"),
		HealthPort:  getEnvOrDefault("WORKER_HEALTH_PORT", "8081"),
	}

	var missing []string
	if cfg.BrokerURL == "" {
		missing = append(missing, "BROKER_URL")
	}
	if cfg.SMTPHost == "" {
		missing = append(missing, "SMTP_HOST")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	delayRaw := getEnvOrDefault("WORKER_SIMULATED_DELAY", "2s")
	delay, err := time.ParseDuration(delayRaw)
	if err != nil || delay < 0 {
		return Config{}, fmt.Errorf("invalid WORKER_SIMULATED_DELAY %q: must be a non-negative duration (e.g. 2s, 500ms)", delayRaw)
	}
	cfg.SimulatedDelay = delay

	return cfg, nil
}

func getEnvOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
