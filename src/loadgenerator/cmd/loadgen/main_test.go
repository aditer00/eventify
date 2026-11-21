package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoadConfigDefaultsAndValidation(t *testing.T) {
	t.Setenv("FRONTEND_ADDR", "")
	t.Setenv("LOAD_USERS", "4")
	t.Setenv("LOAD_INTERVAL", "500ms")
	t.Setenv("LOAD_MAX_REQUESTS", "10")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.FrontendAddr != "http://frontend:8080" || cfg.Users != 4 || cfg.Interval != 500*time.Millisecond || cfg.MaxRequests != 10 {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	t.Setenv("LOAD_USERS", "0")
	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for LOAD_USERS=0")
	}
}

func TestPickOpenEvent(t *testing.T) {
	ev, ok := pickOpenEvent([]eventSummary{
		{ID: 1, Title: "Full Event", RemainingSeats: 0},
		{ID: 2, Title: "Open Event", RemainingSeats: 5},
	})
	if !ok || ev.ID != 2 {
		t.Fatalf("expected open event ID 2, got ok=%v ev=%+v", ok, ev)
	}
}

func TestRunIterationListsAndRegisters(t *testing.T) {
	var postCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Handled-By", "replica-test")
		if r.Method == http.MethodGet && r.URL.Path == "/api/events" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"events":[{"id":1,"title":"Workshop","remaining_seats":10}]}`))
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/events/1/registrations" {
			postCount.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"registration":{"id":1}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	runIteration(context.Background(), srv.Client(), srv.URL, 1, 1, logger)

	if postCount.Load() != 1 {
		t.Fatalf("expected 1 registration POST, got %d", postCount.Load())
	}
}
