package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type Config struct {
	FrontendAddr string
	Users        int
	Interval     time.Duration
	MaxRequests  int // 0 means run continuously until SIGINT/SIGTERM
}

type eventSummary struct {
	ID             int64  `json:"id"`
	Title          string `json:"title"`
	RemainingSeats int    `json:"remaining_seats"`
}

func loadConfig() (Config, error) {
	addr := strings.TrimRight(getEnvOrDefault("FRONTEND_ADDR", "http://frontend:8080"), "/")

	usersRaw := getEnvOrDefault("LOAD_USERS", "3")
	users, err := strconv.Atoi(usersRaw)
	if err != nil || users <= 0 {
		return Config{}, fmt.Errorf("invalid LOAD_USERS %q: must be a positive integer", usersRaw)
	}

	intervalRaw := getEnvOrDefault("LOAD_INTERVAL", "1s")
	interval, err := time.ParseDuration(intervalRaw)
	if err != nil || interval <= 0 {
		return Config{}, fmt.Errorf("invalid LOAD_INTERVAL %q: must be a positive duration", intervalRaw)
	}

	maxReqRaw := getEnvOrDefault("LOAD_MAX_REQUESTS", "0")
	maxReq, err := strconv.Atoi(maxReqRaw)
	if err != nil || maxReq < 0 {
		return Config{}, fmt.Errorf("invalid LOAD_MAX_REQUESTS %q: must be >= 0", maxReqRaw)
	}

	return Config{
		FrontendAddr: addr,
		Users:        users,
		Interval:     interval,
		MaxRequests:  maxReq,
	}, nil
}

func getEnvOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func pickOpenEvent(events []eventSummary) (eventSummary, bool) {
	for _, ev := range events {
		if ev.RemainingSeats > 0 {
			return ev, true
		}
	}
	return eventSummary{}, false
}

func runIteration(ctx context.Context, client *http.Client, baseURL string, workerID int, seq int64, logger *slog.Logger) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/events", nil)
	if err != nil {
		logger.Error("build list events request failed", "worker", workerID, "error", err.Error())
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		logger.Warn("list events request failed", "worker", workerID, "error", err.Error())
		return
	}
	var listResp struct {
		Events []eventSummary `json:"events"`
	}
	handledBy := resp.Header.Get("X-Handled-By")
	decodeErr := json.NewDecoder(resp.Body).Decode(&listResp)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || decodeErr != nil {
		logger.Warn("unexpected list events response", "worker", workerID, "status", resp.StatusCode)
		return
	}

	ev, ok := pickOpenEvent(listResp.Events)
	if !ok {
		logger.Info("no open events with remaining seats", "worker", workerID, "handled_by", handledBy)
		return
	}

	payload, _ := json.Marshal(map[string]string{
		"name":  fmt.Sprintf("Load User %d-%d", workerID, seq),
		"email": fmt.Sprintf("loadgen-%d-%d-%d@loadgen.local", workerID, seq, time.Now().UnixNano()),
	})
	postURL := fmt.Sprintf("%s/api/events/%d/registrations", baseURL, ev.ID)
	postReq, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, bytes.NewReader(payload))
	if err != nil {
		logger.Error("build registration request failed", "worker", workerID, "error", err.Error())
		return
	}
	postReq.Header.Set("Content-Type", "application/json")

	postResp, err := client.Do(postReq)
	if err != nil {
		logger.Warn("registration request failed", "worker", workerID, "event_id", ev.ID, "error", err.Error())
		return
	}
	postHandledBy := postResp.Header.Get("X-Handled-By")
	_ = postResp.Body.Close()

	logger.Info("loadgen_registration",
		"worker", workerID,
		"event_id", ev.ID,
		"status", postResp.StatusCode,
		"list_handled_by", handledBy,
		"post_handled_by", postHandledBy,
	)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := loadConfig()
	if err != nil {
		logger.Error("configuration error", "error", err.Error())
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := &http.Client{Timeout: 5 * time.Second}
	logger.Info("loadgenerator started",
		"frontend_addr", cfg.FrontendAddr,
		"users", cfg.Users,
		"interval", cfg.Interval.String(),
		"max_requests", cfg.MaxRequests,
	)

	var total atomic.Int64
	var wg sync.WaitGroup

	for i := 1; i <= cfg.Users; i++ {
		workerID := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(cfg.Interval)
			defer ticker.Stop()

			for {
				seq := total.Add(1)
				if cfg.MaxRequests > 0 && int(seq) > cfg.MaxRequests {
					return
				}
				runIteration(ctx, client, cfg.FrontendAddr, workerID, seq, logger)

				if cfg.MaxRequests > 0 && int(total.Load()) >= cfg.MaxRequests {
					return
				}

				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}

	wg.Wait()
	logger.Info("loadgenerator stopped cleanly", "total_iterations", total.Load())
}
