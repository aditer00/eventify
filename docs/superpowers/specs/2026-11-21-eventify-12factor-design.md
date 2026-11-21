# Design Spec: Eventify — 12-Factor App Go Microservices Lab

**Date:** 2026-11-21  
**Target Audience:** DevOps Engineer (learning 12-Factor App principles hands-on)  
**Runtime:** Docker Compose (local experimentation)

---

## 1. Intent & Why

This project is a hands-on learning lab to study and verify all **12-Factor App** principles on a Go microservices architecture from a DevOps perspective.

An **event registration system** is used purely as a minimal, relatable case study:
- Business logic is intentionally kept thin so attention stays on operational and 12-factor practices (config injection, attached backing services, stateless scaling, async concurrency, graceful shutdown, structured logging, and one-off admin tasks).
- A lightweight browser GUI (for both users and admin) and a local SMTP inbox (Mailpit) make experiments visual and immediately verifiable alongside CLI/Docker commands.

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
- Demonstrate all **12 Factors (I–XII)** concretely and verifiably using Go services and Docker Compose.
- Support an **asynchronous email notification** flow when a user registers for an event, inspectable in real time via a local SMTP inbox UI (Mailpit).
- Provide a minimal, zero-build-overhead **Web GUI** (`/` for users to view events and register without login; `/admin` for admin to log in and create events).
- Provide a **DevOps verification playbook** (`docs/12-factor-lab.md`) with exact Docker Compose commands to test scaling, config swaps without rebuild, graceful vs. forced shutdown, log streaming, and one-off admin processes.

### Non-Goals
- Full user account management (user signup, password reset, RBAC, OAuth).
- Complex event domain features (payments, ticketing QR codes, waitlists, seat selection).
- Frontend SPA frameworks (React/Vite/Node.js).
- Kubernetes manifests, Helm charts, and Kustomize overlays (only placeholder directories `kubernetes-manifests/`, `helm-chart/`, and `kustomize/` are scaffolded for future labs; active implementation focuses exclusively on `docker/`).

### Anti-Goals
- Over-engineered Go architecture (heavy DDD layers or unnecessary frameworks) that obscures the 12-Factor mechanics.
- Hardcoded secrets, connection strings, or hostnames anywhere in Go code or frontend JS.
- Stateful in-memory sessions or local disk writes (logs, uploads) inside application containers.
- Requiring external paid services or real email credentials to run locally.

---

## 3. Constraints

- **Language:** Go (standard library `net/http` + `log/slog` preferred, minimal external drivers for PostgreSQL, RabbitMQ, JWT).
- **Runtime:** Docker Compose (must run cleanly with `docker compose up --build`).
- **Frontend:** Static HTML + vanilla JS + minimal CSS served by Nginx (no Node/npm build step).
- **Local-only backing services:** PostgreSQL, RabbitMQ (with Management UI), and Mailpit (SMTP + Web UI).

---

## 4. Approaches Considered

### Approach 1: 2 Go Services (`registrationservice` + `notificationservice`) + Nginx Frontend/LB + Postgres, RabbitMQ, Mailpit *(Selected)*
- **Shape:** Two independent Go services (each with its own `go.mod` and multi-stage `Dockerfile`) plus an Nginx `frontend` container serving static HTML/JS (styled using the tokens in `DESIGN.md`) and reverse-proxying `/api/*` to `registrationservice`. One-off `migrate` / `seed-admin` commands run from the `registrationservice` image.
- **Trade-offs:** Cleanest balance between realistic microservices (sync HTTP API + async worker + reverse proxy) and low operational overhead. Every 12-Factor principle is directly testable without juggling unnecessary services.

### Approach 2: 3 Go Services (`event-api`, `registrationservice`, `notificationservice`) + Nginx + Postgres & RabbitMQ
- **Shape:** Splits event CRUD into a separate `event-api` called synchronously over HTTP by `registrationservice`.
- **Trade-offs:** Closer to a multi-team production microservice topology, but adds extra service wiring and config overhead without adding new 12-Factor learning value.

### Approach 3: Single Codebase, Multi-Process (1 Go Image running as `api`, `worker`, `migrate`) + Postgres & Redis
- **Shape:** One Go binary and Docker image invoked with different subcommands, using Redis Streams as broker.
- **Trade-offs:** Lightest footprint and most literal interpretation of Factor I/V, but feels more like a multi-process monolith than separate microservices and lacks RabbitMQ's visual queue/consumer inspection UI.

**Decision:** **Approach 1** was selected by the user, with lightweight stateless JWT auth for admin, no login for users, a minimal GUI for both, and email notifications upon registration.

---

## 5. System Architecture & Data Flow

```
Browser
  │
  ├── GET /              ──► frontend (Nginx :8080) ──► static user GUI (index.html)
  ├── GET /admin         ──► frontend (Nginx :8080) ──► static admin GUI (admin.html)
  └── /api/*             ──► frontend (Nginx :8080) ──► reverse proxy / load balancer
                                                             │
                                                             ▼
                                                 registrationservice (Go :8080, scalable)
                                                   ├── PostgreSQL (events, registrations, admins)
                                                   └── RabbitMQ (publish: registration.created)
                                                             │
                                                             ▼
                                                 notificationservice (Go, scalable)
                                                   └── Mailpit SMTP (:1025) ──► Web UI (:8025)

One-off Admin (Factor XII):
  docker compose run --rm registrationservice migrate
  docker compose run --rm registrationservice seed-admin
```

### Core Flows
1. **Bootstrap (Factor XII):** Operator runs `migrate` (creates `admins`, `events`, `registrations` tables) and `seed-admin` (creates initial admin account from `ADMIN_EMAIL` / `ADMIN_PASSWORD` env vars, idempotent).
2. **Admin Login & Event Creation:**
   - Admin opens `http://localhost:8080/admin`, submits email/password to `POST /api/admin/login`.
   - `registrationservice` verifies credentials against PostgreSQL and returns a **stateless JWT** signed with `JWT_SECRET`.
   - Admin creates an event via `POST /api/admin/events` (header `Authorization: Bearer <token>`) with `title`, `description`, `event_date`, and `capacity`.
   - Admin can also view events and attendee counts via `GET /api/admin/events`.
3. **User Event Listing & Registration (No Login):**
   - User opens `http://localhost:8080/`, which fetches `GET /api/events` (shows title, date, remaining seats).
   - User submits `name` and `email` to `POST /api/events/{id}/registrations`.
   - `registrationservice` validates remaining capacity in a PostgreSQL transaction, inserts the registration, publishes a `registration.created` JSON message to a durable RabbitMQ queue, and responds `202 Accepted` with the registration ID.
   - Every API response includes an `X-Handled-By: <container-hostname>` header (displayed subtly in the GUI) so scaling `registrationservice` behind Nginx is immediately visible.
4. **Async Email Notification:**
   - `notificationservice` consumes `registration.created` with `prefetch=1` and manual `Ack`/`Nack`.
   - It waits for a configurable `WORKER_SIMULATED_DELAY` (default `2s`) to make concurrency scaling and graceful shutdown observable.
   - It sends a confirmation email via SMTP (`SMTP_HOST:SMTP_PORT`, `SMTP_FROM`) containing the event title, date, and registration ID.
   - Locally, Mailpit captures the email and displays it at `http://localhost:8025`.
   - `notificationservice` does **not** connect to PostgreSQL; it stays decoupled as a pure async consumer + SMTP sender.

---

## 6. Explicit Mapping to the 12 Factors

| Factor | Implementation in Eventify | DevOps Verification Experiment |
|---|---|---|
| **I. Codebase** | Single Git repo (`eventify`) with cleanly separated service directories (`src/frontend`, `src/registrationservice`, `src/notificationservice`). | Track one repo, run multiple environments via env files (`dev` vs `prod-like`). |
| **II. Dependencies** | Explicit `go.mod` & `go.sum` per service; multi-stage Dockerfiles (`golang` → minimal `alpine`/`distroless`) with zero host Go/tool dependencies. | Build images on a clean host with only Docker installed. |
| **III. Config** | All config via env vars (`PORT`, `DATABASE_URL`, `RABBITMQ_URL`, `JWT_SECRET`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, `WORKER_SIMULATED_DELAY`, `LOG_LEVEL`). Fail-fast on missing required vars. `.env.example` committed, `.env` gitignored. | Change `WORKER_SIMULATED_DELAY` or `JWT_SECRET` in env and restart container without rebuilding image. |
| **IV. Backing Services** | PostgreSQL, RabbitMQ, and Mailpit (SMTP) attached purely via URLs/env vars. | Swap `SMTP_HOST` (e.g., Mailpit → another SMTP server) via env only, zero code changes. |
| **V. Build, Release, Run** | `docker compose build` creates immutable images (Build); combining image + `.env` produces a Release; `docker compose up --no-build` runs it (Run). | Build once, run with two different `.env` files without rebuilding. |
| **VI. Processes** | Stateless `registrationservice` (JWT auth, no in-memory session or disk writes) and stateless `notificationservice`. | Scale `registrationservice=3`, log in as admin, create multiple events—requests rotate across `X-Handled-By` hostnames while JWT remains valid. |
| **VII. Port Binding** | `registrationservice` binds self-contained Go HTTP server to `$PORT`; `notificationservice` exposes `/healthz` on `$HEALTH_PORT`. | Change `PORT` env var and verify self-contained binding. |
| **VIII. Concurrency** | Independent horizontal scaling of web and worker process types. | `docker compose up -d --scale registrationservice=3 --scale notificationservice=3` and burst registrations; observe RabbitMQ UI (`:15672`) distributing messages across 3 consumers. |
| **IX. Disposability** | Fast startup (<1s), `SIGTERM`/`SIGINT` graceful shutdown: API drains active HTTP requests; worker stops fetching new messages, finishes in-flight job + acks before exiting. | Trigger registration with `WORKER_SIMULATED_DELAY=5s`, send `docker compose stop notificationservice` (graceful: email still arrives & message acked) vs `docker kill -s SIGKILL` (unacked message requeued to another worker). |
| **X. Dev/Prod Parity** | Identical Docker images and backing service engines (Postgres, RabbitMQ, SMTP) across dev and prod-like Compose overrides (`docker-compose.yml` + `docker-compose.prod.yml`). | Run both profiles and verify only config/replicas/ports differ, not code or backing service types. |
| **XI. Logs** | Structured JSON logs (`log/slog`) exclusively to `stdout`; no log files inside containers. | `docker compose logs -f registrationservice notificationservice` and filter JSON fields (`jq`). |
| **XII. Admin Processes** | `migrate` and `seed-admin` subcommands baked into `registrationservice` binary and executed as one-off containers against the same release config. | `docker compose run --rm registrationservice migrate` and `seed-admin`. |

---

## 7. Repository Structure

```text
eventify/
├── DESIGN.md                     # Visual design tokens for src/frontend
├── .gitignore
├── README.md                     # Quickstart & architecture overview
├── docker/                       # Active focus: Docker Compose runtime & env templates
│   ├── docker-compose.yml        # Base stack (Postgres, RabbitMQ, Mailpit, services, frontend)
│   ├── docker-compose.prod.yml   # Prod-like override (multi-replica, minimal exposed ports, restart policies)
│   └── .env.example              # Documented environment variables template
├── kubernetes-manifests/         # Placeholder for future Kubernetes lab
├── helm-chart/                   # Placeholder for future Helm lab
├── kustomize/                    # Placeholder for future Kustomize lab
├── docs/
│   ├── 12-factor-lab.md          # Hands-on DevOps verification playbook (Factors I–XII)
│   └── superpowers/specs/        # Design spec
└── src/
    ├── frontend/
    │   ├── Dockerfile            # Nginx serving static GUI + reverse proxy
    │   ├── nginx.conf            # Dynamic DNS resolver for scaled registrationservice replicas
    │   └── public/
    │       ├── index.html        # User GUI: list events + register form (no login)
    │       ├── admin.html        # Admin GUI: JWT login + create event + view registrations
    │       └── style.css         # Minimal styling following DESIGN.md tokens
    ├── registrationservice/
    │   ├── Dockerfile            # Multi-stage Go build
    │   ├── go.mod
    │   ├── cmd/server/main.go    # Subcommands: serve (default), migrate, seed-admin
    │   └── internal/             # config, db, auth, http, mq, migrations
    └── notificationservice/
        ├── Dockerfile            # Multi-stage Go build
        ├── go.mod
        ├── cmd/worker/main.go    # RabbitMQ consumer + /healthz + graceful shutdown
        └── internal/             # config, mq, mailer
```

---

## 8. Builder Calls & Open Details Left to Implementation

The following are our design calls (adjustable before implementation):
- **Mailpit** as the local SMTP backing service (`:1025` SMTP, `:8025` Web UI) so email notifications are genuinely sent over SMTP and visually inspectable without external credentials.
- **Nginx Docker DNS resolver** (`resolver 127.0.0.11 valid=5s;`) in `nginx.conf` so `docker compose up --scale registrationservice=3` actually load-balances across all scaled replicas without restarting Nginx.
- **Database schema** kept minimal: `admins (id, email, password_hash, created_at)`, `events (id, title, description, event_date, capacity, created_at)`, `registrations (id, event_id, attendee_name, attendee_email, created_at)` with unique constraint on `(event_id, attendee_email)` to prevent duplicate registrations.
- **RabbitMQ resilience & pluggable broker interface:** `EventPublisher` (in `registrationservice`) and `EventConsumer` (in `notificationservice`) wrap the message broker behind thin interfaces selected via `BROKER_TYPE=rabbitmq` + `BROKER_URL`, so migrating to Kafka or GCP Pub/Sub later only requires adding a new adapter file without changing HTTP/DB/mailer logic. Includes startup retry loop with backoff, durable queue, and persistent messages.
- **Left to the builder:** exact Go internal package layout, SQL migration files, exact HTML/CSS layout of the two minimal pages, and unit/integration test structure.
