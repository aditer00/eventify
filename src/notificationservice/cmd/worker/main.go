package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aditya/eventify/src/notificationservice/internal/config"
	"github.com/aditya/eventify/src/notificationservice/internal/mailer"
	"github.com/aditya/eventify/src/notificationservice/internal/mq"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		logger.Error("configuration error", "error", err.Error())
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "unknown"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	consumer, err := mq.NewConsumer(ctx, cfg.BrokerType, cfg.BrokerURL, cfg.BrokerQueue, logger)
	if err != nil {
		logger.Error("message broker connection failed", "broker_type", cfg.BrokerType, "error", err.Error())
		os.Exit(1)
	}
	defer func() {
		if closeErr := consumer.Close(); closeErr != nil {
			logger.Warn("error closing consumer", "error", closeErr.Error())
		}
	}()

	smtpMailer := mailer.NewSMTPMailer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPFrom)

	// Lightweight /healthz server for container healthchecks (12-Factor VII).
	healthMux := http.NewServeMux()
	healthMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":   "ok",
			"hostname": hostname,
		})
	})
	healthSrv := &http.Server{
		Addr:              ":" + cfg.HealthPort,
		Handler:           healthMux,
		ReadHeaderTimeout: 3 * time.Second,
	}
	go func() {
		if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Warn("health server stopped", "error", err.Error())
		}
	}()

	logger.Info("notificationservice started",
		"env", cfg.AppEnv,
		"broker_type", cfg.BrokerType,
		"queue", cfg.BrokerQueue,
		"smtp_host", cfg.SMTPHost,
		"simulated_delay", cfg.SimulatedDelay.String(),
		"hostname", hostname,
	)

	err = consumer.Consume(ctx, func(jobCtx context.Context, evt mq.RegistrationCreatedEvent) error {
		logger.Info("processing registration notification",
			"registration_id", evt.RegistrationID,
			"event_id", evt.EventID,
			"email", evt.AttendeeEmail,
			"simulated_delay", cfg.SimulatedDelay.String(),
			"hostname", hostname,
		)

		if cfg.SimulatedDelay > 0 {
			time.Sleep(cfg.SimulatedDelay)
		}

		if err := smtpMailer.SendRegistrationConfirmation(jobCtx, evt); err != nil {
			return err
		}

		logger.Info("confirmation email sent",
			"registration_id", evt.RegistrationID,
			"email", evt.AttendeeEmail,
			"hostname", hostname,
		)
		return nil
	})

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = healthSrv.Shutdown(shutdownCtx)

	if err != nil {
		logger.Error("consumer exited with error", "error", err.Error())
		os.Exit(1)
	}
	logger.Info("notificationservice stopped cleanly", "hostname", hostname)
}
