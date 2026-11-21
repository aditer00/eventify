package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aditya/eventify/src/registrationservice/internal/auth"
	"github.com/aditya/eventify/src/registrationservice/internal/config"
	"github.com/aditya/eventify/src/registrationservice/internal/db"
	"github.com/aditya/eventify/src/registrationservice/internal/httpapi"
	"github.com/aditya/eventify/src/registrationservice/internal/mq"
)

func main() {
	mode := "serve"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	cfg, err := config.Load(mode)
	if err != nil {
		logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		logger.Error("configuration error", "mode", mode, "error", err.Error())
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

	pool, err := db.Connect(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		logger.Error("database connection failed", "error", err.Error())
		os.Exit(1)
	}
	defer pool.Close()

	switch mode {
	case "migrate":
		if err := db.Migrate(ctx, pool); err != nil {
			logger.Error("migration failed", "error", err.Error())
			os.Exit(1)
		}
		logger.Info("database schema migration completed", "hostname", hostname)
		return

	case "seed-admin":
		if err := db.SeedAdmin(ctx, pool, cfg.AdminEmail, cfg.AdminPassword); err != nil {
			logger.Error("admin seed failed", "error", err.Error())
			os.Exit(1)
		}
		logger.Info("admin account seeded", "email", cfg.AdminEmail, "hostname", hostname)
		return

	case "serve":
		pub, err := mq.NewPublisher(ctx, cfg.BrokerType, cfg.BrokerURL, cfg.BrokerQueue, logger)
		if err != nil {
			logger.Error("message broker connection failed", "broker_type", cfg.BrokerType, "error", err.Error())
			os.Exit(1)
		}
		defer func() {
			if closeErr := pub.Close(); closeErr != nil {
				logger.Warn("error closing broker publisher", "error", closeErr.Error())
			}
		}()

		store := db.NewPostgresStore(pool)
		authMgr := auth.NewManager(cfg.JWTSecret, 12*time.Hour)
		api := httpapi.NewServer(store, pub, authMgr, logger, hostname)

		httpSrv := &http.Server{
			Addr:              ":" + cfg.Port,
			Handler:           api,
			ReadHeaderTimeout: 5 * time.Second,
		}

		errCh := make(chan error, 1)
		go func() {
			logger.Info("registrationservice started",
				"port", cfg.Port,
				"env", cfg.AppEnv,
				"broker_type", cfg.BrokerType,
				"hostname", hostname,
			)
			if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
			close(errCh)
		}()

		select {
		case err := <-errCh:
			if err != nil {
				logger.Error("http server error", "error", err.Error())
				os.Exit(1)
			}
		case <-ctx.Done():
			logger.Info("shutdown signal received, draining http connections", "hostname", hostname)
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := httpSrv.Shutdown(shutdownCtx); err != nil {
				logger.Error("graceful shutdown failed", "error", err.Error())
				os.Exit(1)
			}
			logger.Info("registrationservice stopped cleanly", "hostname", hostname)
		}
	}
}
