package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound          = errors.New("resource not found")
	ErrEventFull         = errors.New("event capacity reached")
	ErrAlreadyRegistered = errors.New("email already registered for this event")
)

type Admin struct {
	ID           int64
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

type Event struct {
	ID              int64     `json:"id"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	EventDate       time.Time `json:"event_date"`
	Capacity        int       `json:"capacity"`
	RegisteredCount int       `json:"registered_count"`
	RemainingSeats  int       `json:"remaining_seats"`
	CreatedAt       time.Time `json:"created_at"`
}

type CreateEventInput struct {
	Title       string
	Description string
	EventDate   time.Time
	Capacity    int
}

type Registration struct {
	ID            int64     `json:"id"`
	EventID       int64     `json:"event_id"`
	AttendeeName  string    `json:"attendee_name"`
	AttendeeEmail string    `json:"attendee_email"`
	CreatedAt     time.Time `json:"created_at"`
}

type EventWithRegistrations struct {
	Event
	Registrations []Registration `json:"registrations"`
}

type Store interface {
	GetAdminByEmail(ctx context.Context, email string) (Admin, error)
	ListEvents(ctx context.Context) ([]Event, error)
	ListEventsWithRegistrations(ctx context.Context) ([]EventWithRegistrations, error)
	CreateEvent(ctx context.Context, input CreateEventInput) (Event, error)
	CreateRegistration(ctx context.Context, eventID int64, name, email string) (Registration, Event, error)
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// Connect establishes a PostgreSQL pool with bounded startup retry/backoff
// to handle backing service startup ordering gracefully (12-Factor IV & IX).
func Connect(ctx context.Context, databaseURL string, logger *slog.Logger) (*pgxpool.Pool, error) {
	var lastErr error
	for attempt := 1; attempt <= 15; attempt++ {
		pool, err := pgxpool.New(ctx, databaseURL)
		if err == nil {
			if pingErr := pool.Ping(ctx); pingErr == nil {
				return pool, nil
			} else {
				pool.Close()
				err = pingErr
			}
		}
		lastErr = err
		logger.Warn("waiting for postgres backing service", "attempt", attempt, "error", err.Error())
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, fmt.Errorf("connect postgres after retries: %w", lastErr)
}

func (s *PostgresStore) GetAdminByEmail(ctx context.Context, email string) (Admin, error) {
	var a Admin
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, created_at
		FROM admins
		WHERE LOWER(email) = LOWER($1)
	`, strings.TrimSpace(email)).Scan(&a.ID, &a.Email, &a.PasswordHash, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Admin{}, ErrNotFound
	}
	if err != nil {
		return Admin{}, fmt.Errorf("query admin: %w", err)
	}
	return a, nil
}

func (s *PostgresStore) ListEvents(ctx context.Context) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.title, e.description, e.event_date, e.capacity,
		       COUNT(r.id)::int AS registered_count, e.created_at
		FROM events e
		LEFT JOIN registrations r ON r.event_id = e.id
		GROUP BY e.id
		ORDER BY e.event_date ASC, e.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	events := make([]Event, 0)
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Title, &e.Description, &e.EventDate, &e.Capacity, &e.RegisteredCount, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		e.RemainingSeats = max(0, e.Capacity-e.RegisteredCount)
		events = append(events, e)
	}
	return events, rows.Err()
}

func (s *PostgresStore) ListEventsWithRegistrations(ctx context.Context) ([]EventWithRegistrations, error) {
	events, err := s.ListEvents(ctx)
	if err != nil {
		return nil, err
	}

	regRows, err := s.pool.Query(ctx, `
		SELECT id, event_id, attendee_name, attendee_email, created_at
		FROM registrations
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list registrations: %w", err)
	}
	defer regRows.Close()

	byEvent := make(map[int64][]Registration)
	for regRows.Next() {
		var r Registration
		if err := regRows.Scan(&r.ID, &r.EventID, &r.AttendeeName, &r.AttendeeEmail, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan registration: %w", err)
		}
		byEvent[r.EventID] = append(byEvent[r.EventID], r)
	}
	if err := regRows.Err(); err != nil {
		return nil, err
	}

	result := make([]EventWithRegistrations, 0, len(events))
	for _, e := range events {
		regs := byEvent[e.ID]
		if regs == nil {
			regs = []Registration{}
		}
		result = append(result, EventWithRegistrations{
			Event:         e,
			Registrations: regs,
		})
	}
	return result, nil
}

func (s *PostgresStore) CreateEvent(ctx context.Context, input CreateEventInput) (Event, error) {
	var e Event
	err := s.pool.QueryRow(ctx, `
		INSERT INTO events (title, description, event_date, capacity)
		VALUES ($1, $2, $3, $4)
		RETURNING id, title, description, event_date, capacity, created_at
	`, input.Title, input.Description, input.EventDate, input.Capacity).Scan(
		&e.ID, &e.Title, &e.Description, &e.EventDate, &e.Capacity, &e.CreatedAt,
	)
	if err != nil {
		return Event{}, fmt.Errorf("insert event: %w", err)
	}
	e.RegisteredCount = 0
	e.RemainingSeats = e.Capacity
	return e, nil
}

func (s *PostgresStore) CreateRegistration(ctx context.Context, eventID int64, name, email string) (Registration, Event, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Registration{}, Event{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var ev Event
	err = tx.QueryRow(ctx, `
		SELECT id, title, description, event_date, capacity, created_at
		FROM events
		WHERE id = $1
		FOR UPDATE
	`, eventID).Scan(&ev.ID, &ev.Title, &ev.Description, &ev.EventDate, &ev.Capacity, &ev.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Registration{}, Event{}, ErrNotFound
	}
	if err != nil {
		return Registration{}, Event{}, fmt.Errorf("lock event: %w", err)
	}

	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM registrations WHERE event_id = $1`, eventID).Scan(&count); err != nil {
		return Registration{}, Event{}, fmt.Errorf("count registrations: %w", err)
	}
	if count >= ev.Capacity {
		return Registration{}, Event{}, ErrEventFull
	}

	var reg Registration
	err = tx.QueryRow(ctx, `
		INSERT INTO registrations (event_id, attendee_name, attendee_email)
		VALUES ($1, $2, $3)
		RETURNING id, event_id, attendee_name, attendee_email, created_at
	`, eventID, strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(email))).Scan(
		&reg.ID, &reg.EventID, &reg.AttendeeName, &reg.AttendeeEmail, &reg.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Registration{}, Event{}, ErrAlreadyRegistered
		}
		return Registration{}, Event{}, fmt.Errorf("insert registration: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Registration{}, Event{}, fmt.Errorf("commit registration tx: %w", err)
	}

	ev.RegisteredCount = count + 1
	ev.RemainingSeats = max(0, ev.Capacity-ev.RegisteredCount)
	return reg, ev, nil
}
