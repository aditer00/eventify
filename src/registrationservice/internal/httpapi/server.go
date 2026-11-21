package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/aditya/eventify/src/registrationservice/internal/auth"
	"github.com/aditya/eventify/src/registrationservice/internal/db"
	"github.com/aditya/eventify/src/registrationservice/internal/mq"
)

type Server struct {
	store     db.Store
	publisher mq.EventPublisher
	authMgr   *auth.Manager
	logger    *slog.Logger
	hostname  string
	mux       *http.ServeMux
}

func NewServer(store db.Store, publisher mq.EventPublisher, authMgr *auth.Manager, logger *slog.Logger, hostname string) *Server {
	s := &Server{
		store:     store,
		publisher: publisher,
		authMgr:   authMgr,
		logger:    logger,
		hostname:  hostname,
		mux:       http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/events", s.handleListEvents)
	s.mux.HandleFunc("POST /api/events/{id}/registrations", s.handleRegister)
	s.mux.HandleFunc("POST /api/admin/login", s.handleAdminLogin)
	s.mux.HandleFunc("GET /api/admin/events", s.requireAdmin(s.handleAdminListEvents))
	s.mux.HandleFunc("POST /api/admin/events", s.requireAdmin(s.handleAdminCreateEvent))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	w.Header().Set("X-Handled-By", s.hostname)
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	s.mux.ServeHTTP(rec, r)
	s.logger.Info("http_request",
		"method", r.Method,
		"path", r.URL.Path,
		"status", rec.status,
		"duration_ms", time.Since(start).Milliseconds(),
		"hostname", s.hostname,
	)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "ok",
		"hostname": s.hostname,
	})
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	events, err := s.store.ListEvents(r.Context())
	if err != nil {
		s.logger.Error("failed to list events", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "failed to load events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":     events,
		"handled_by": s.hostname,
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	eventID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || eventID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid event id")
		return
	}

	var req struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(req.Email)
	if req.Name == "" || req.Email == "" {
		writeError(w, http.StatusBadRequest, "name and email are required")
		return
	}
	if _, err := mail.ParseAddress(req.Email); err != nil {
		writeError(w, http.StatusBadRequest, "invalid email address")
		return
	}

	reg, ev, err := s.store.CreateRegistration(r.Context(), eventID, req.Name, req.Email)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeError(w, http.StatusNotFound, "event not found")
		case errors.Is(err, db.ErrEventFull):
			writeError(w, http.StatusConflict, "event has reached full capacity")
		case errors.Is(err, db.ErrAlreadyRegistered):
			writeError(w, http.StatusConflict, "this email is already registered for the event")
		default:
			s.logger.Error("failed to create registration", "error", err.Error())
			writeError(w, http.StatusInternalServerError, "failed to register attendee")
		}
		return
	}

	evt := mq.RegistrationCreatedEvent{
		RegistrationID: reg.ID,
		EventID:        ev.ID,
		EventTitle:     ev.Title,
		EventDate:      ev.EventDate,
		AttendeeName:   reg.AttendeeName,
		AttendeeEmail:  reg.AttendeeEmail,
		RegisteredAt:   reg.CreatedAt,
	}
	if err := s.publisher.PublishRegistrationCreated(r.Context(), evt); err != nil {
		s.logger.Error("registration saved but notification publish failed",
			"registration_id", reg.ID,
			"error", err.Error(),
		)
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"registration": reg,
		"event_title":  ev.Title,
		"handled_by":   s.hostname,
		"message":      "Registration accepted. Confirmation email has been queued.",
	})
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	if req.Email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "email and password are required")
		return
	}

	admin, err := s.store.GetAdminByEmail(r.Context(), req.Email)
	if err != nil || !db.VerifyPassword(admin.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	token, err := s.authMgr.GenerateToken(admin.Email)
	if err != nil {
		s.logger.Error("failed to generate jwt", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "failed to create session token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"email":      admin.Email,
		"handled_by": s.hostname,
	})
}

func (s *Server) handleAdminListEvents(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListEventsWithRegistrations(r.Context())
	if err != nil {
		s.logger.Error("failed to list admin events", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "failed to load events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":     items,
		"handled_by": s.hostname,
	})
}

func (s *Server) handleAdminCreateEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		EventDate   string `json:"event_date"`
		Capacity    int    `json:"capacity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	if req.Title == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	if req.Capacity <= 0 {
		writeError(w, http.StatusBadRequest, "capacity must be greater than zero")
		return
	}

	eventDate, err := parseEventDate(req.EventDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "event_date must be a valid RFC3339 or YYYY-MM-DDTHH:MM timestamp")
		return
	}

	ev, err := s.store.CreateEvent(r.Context(), db.CreateEventInput{
		Title:       req.Title,
		Description: req.Description,
		EventDate:   eventDate,
		Capacity:    req.Capacity,
	})
	if err != nil {
		s.logger.Error("failed to create event", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "failed to create event")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"event":      ev,
		"handled_by": s.hostname,
	})
}

type contextKey string

const adminEmailContextKey contextKey = "admin_email"

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(raw, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		tokenStr := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
		claims, err := s.authMgr.ParseToken(tokenStr)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), adminEmailContextKey, claims.Email)
		next(w, r.WithContext(ctx))
	}
}

func parseEventDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04",
		"2006-01-02 15:04",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("invalid date format")
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
