package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aditya/eventify/src/registrationservice/internal/auth"
	"github.com/aditya/eventify/src/registrationservice/internal/db"
	"github.com/aditya/eventify/src/registrationservice/internal/mq"
)

type mockStore struct {
	admin        db.Admin
	events       []db.Event
	registerErr  error
	createdEvent db.Event
}

func (m *mockStore) GetAdminByEmail(_ context.Context, email string) (db.Admin, error) {
	if email == m.admin.Email {
		return m.admin, nil
	}
	return db.Admin{}, db.ErrNotFound
}

func (m *mockStore) ListEvents(_ context.Context) ([]db.Event, error) {
	return m.events, nil
}

func (m *mockStore) ListEventsWithRegistrations(_ context.Context) ([]db.EventWithRegistrations, error) {
	out := make([]db.EventWithRegistrations, 0, len(m.events))
	for _, e := range m.events {
		out = append(out, db.EventWithRegistrations{Event: e, Registrations: []db.Registration{}})
	}
	return out, nil
}

func (m *mockStore) CreateEvent(_ context.Context, in db.CreateEventInput) (db.Event, error) {
	ev := db.Event{
		ID:             10,
		Title:          in.Title,
		Description:    in.Description,
		EventDate:      in.EventDate,
		Capacity:       in.Capacity,
		RemainingSeats: in.Capacity,
		CreatedAt:      time.Now().UTC(),
	}
	m.createdEvent = ev
	return ev, nil
}

func (m *mockStore) CreateRegistration(_ context.Context, eventID int64, name, email string) (db.Registration, db.Event, error) {
	if m.registerErr != nil {
		return db.Registration{}, db.Event{}, m.registerErr
	}
	reg := db.Registration{
		ID:            42,
		EventID:       eventID,
		AttendeeName:  name,
		AttendeeEmail: email,
		CreatedAt:     time.Now().UTC(),
	}
	ev := db.Event{
		ID:        eventID,
		Title:     "12-Factor Workshop",
		EventDate: time.Now().Add(24 * time.Hour).UTC(),
		Capacity:  10,
	}
	return reg, ev, nil
}

type mockPublisher struct {
	published []mq.RegistrationCreatedEvent
}

func (p *mockPublisher) PublishRegistrationCreated(_ context.Context, evt mq.RegistrationCreatedEvent) error {
	p.published = append(p.published, evt)
	return nil
}

func (p *mockPublisher) Close() error { return nil }

func newTestServer(t *testing.T, st *mockStore, pub *mockPublisher) (*Server, *auth.Manager) {
	t.Helper()
	hash, err := db.HashPassword("admin1234")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	st.admin = db.Admin{ID: 1, Email: "admin@eventify.local", PasswordHash: hash}
	authMgr := auth.NewManager("test-secret-32-chars-minimum-val", time.Hour)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewServer(st, pub, authMgr, logger, "replica-1"), authMgr
}

func TestListEventsIncludesHostnameHeader(t *testing.T) {
	st := &mockStore{events: []db.Event{{ID: 1, Title: "Go Cloud Native", Capacity: 50, RemainingSeats: 50}}}
	pub := &mockPublisher{}
	srv, _ := newTestServer(t, st, pub)

	req := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("X-Handled-By"); got != "replica-1" {
		t.Errorf("expected X-Handled-By replica-1, got %q", got)
	}
}

func TestRegisterSuccessPublishesEventAndReturns202(t *testing.T) {
	st := &mockStore{}
	pub := &mockPublisher{}
	srv, _ := newTestServer(t, st, pub)

	body := bytes.NewBufferString(`{"name":"Rina","email":"rina@example.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/events/1/registrations", body)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d (%s)", rec.Code, rec.Body.String())
	}
	if len(pub.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.published))
	}
	if pub.published[0].AttendeeEmail != "rina@example.com" {
		t.Errorf("expected attendee email rina@example.com, got %q", pub.published[0].AttendeeEmail)
	}
}

func TestRegisterDuplicateAndFullReturn409WithoutPublishing(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"duplicate", db.ErrAlreadyRegistered},
		{"full", db.ErrEventFull},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &mockStore{registerErr: tc.err}
			pub := &mockPublisher{}
			srv, _ := newTestServer(t, st, pub)

			body := bytes.NewBufferString(`{"name":"Rina","email":"rina@example.com"}`)
			req := httptest.NewRequest(http.MethodPost, "/api/events/1/registrations", body)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			if rec.Code != http.StatusConflict {
				t.Fatalf("expected 409, got %d", rec.Code)
			}
			if len(pub.published) != 0 {
				t.Fatalf("expected 0 published events on conflict, got %d", len(pub.published))
			}
		})
	}
}

func TestAdminCreateEventRequiresValidJWT(t *testing.T) {
	st := &mockStore{}
	pub := &mockPublisher{}
	srv, authMgr := newTestServer(t, st, pub)

	payload := `{"title":"DevOps Meetup","description":"12-Factor deep dive","event_date":"2026-12-01T10:00","capacity":25}`

	// Missing token -> 401
	req := httptest.NewRequest(http.MethodPost, "/api/admin/events", bytes.NewBufferString(payload))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Bad token -> 401
	req = httptest.NewRequest(http.MethodPost, "/api/admin/events", bytes.NewBufferString(payload))
	req.Header.Set("Authorization", "Bearer invalid.jwt.token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with bad token, got %d", rec.Code)
	}

	// Valid token -> 201
	token, err := authMgr.GenerateToken("admin@eventify.local")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/admin/events", bytes.NewBufferString(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with valid token, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestAdminLoginReturnsValidJWT(t *testing.T) {
	st := &mockStore{}
	pub := &mockPublisher{}
	srv, authMgr := newTestServer(t, st, pub)

	req := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"email":"admin@eventify.local","password":"admin1234"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if _, err := authMgr.ParseToken(resp.Token); err != nil {
		t.Fatalf("expected returned token to parse cleanly, got %v", err)
	}
}
