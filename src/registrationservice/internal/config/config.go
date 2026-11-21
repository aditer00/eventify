package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	AppEnv        string
	LogLevel      slog.Level
	Port          string
	DatabaseURL   string
	BrokerType    string
	BrokerURL     string
	BrokerQueue   string
	JWTSecret     string
	AdminEmail    string
	AdminPassword string
}

// Load parses and validates runtime configuration from environment variables
// (12-Factor III: strict separation of config from code; fail fast on missing values).
func Load(mode string) (Config, error) {
	cfg := Config{
		AppEnv:        getEnvOrDefault("APP_ENV", "development"),
		LogLevel:      parseLogLevel(getEnvOrDefault("LOG_LEVEL", "info")),
		Port:          getEnvOrDefault("PORT", "8080"),
		DatabaseURL:   strings.TrimSpace(os.Getenv("DATABASE_URL")),
		BrokerType:    strings.ToLower(getEnvOrDefault("BROKER_TYPE", "rabbitmq")),
		BrokerURL:     strings.TrimSpace(os.Getenv("BROKER_URL")),
		BrokerQueue:   getEnvOrDefault("BROKER_QUEUE", "registration.created"),
		JWTSecret:     strings.TrimSpace(os.Getenv("JWT_SECRET")),
		AdminEmail:    strings.TrimSpace(os.Getenv("ADMIN_EMAIL")),
		AdminPassword: strings.TrimSpace(os.Getenv("ADMIN_PASSWORD")),
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}

	switch mode {
	case "serve":
		if cfg.BrokerURL == "" {
			missing = append(missing, "BROKER_URL")
		}
		if cfg.JWTSecret == "" {
			missing = append(missing, "JWT_SECRET")
		}
	case "migrate":
		// Only DATABASE_URL is required for schema migration.
	case "seed-admin":
		if cfg.AdminEmail == "" {
			missing = append(missing, "ADMIN_EMAIL")
		}
		if cfg.AdminPassword == "" {
			missing = append(missing, "ADMIN_PASSWORD")
		}
	default:
		return Config{}, fmt.Errorf("unsupported command mode: %q", mode)
	}

	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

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
