# Eventify — 12-Factor App Go Microservices Lab Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a hands-on 12-Factor App learning lab for a DevOps engineer using Go microservices (`registrationservice`, `notificationservice`), an Nginx static GUI + load balancer (`frontend`), PostgreSQL, RabbitMQ, and Mailpit running on Docker Compose.

**Architecture:** Two independent Go services under `src/` communicate asynchronously via a pluggable broker interface (`EventPublisher` / `EventConsumer`, defaulting to RabbitMQ via `BROKER_TYPE=rabbitmq`). `frontend` serves clean static HTML/CSS/JS pages (following `DESIGN.md` + `antislop-ui` rules) and reverse-proxies `/api/*` to `registrationservice` using Docker's embedded DNS resolver so horizontal scaling works live. One-off admin commands (`migrate`, `seed-admin`) run from the `registrationservice` container image.

**Tech Stack:** Go 1.24 (standard `net/http`, `log/slog`, `net/smtp`, `pgx/v5`, `amqp091-go`, `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`), PostgreSQL 16, RabbitMQ 3.13 Management, Mailpit, Nginx 1.27 Alpine, Docker Compose v5. Note: Go is not installed on the host; all `go mod tidy` and `go test ./...` commands run inside `golang:1.24-alpine` containers (directly validating Factor II).

**Spec:** `docs/superpowers/specs/2026-11-21-eventify-12factor-design.md`

## Global Constraints

- Directory layout MUST be exact: `src/frontend/`, `src/registrationservice/`, `src/notificationservice/`, `docker/`, `kubernetes-manifests/`, `helm-chart/`, `kustomize/`, `docs/`.
- Active implementation focuses exclusively on `docker/` + `src/`; `kubernetes-manifests/`, `helm-chart/`, and `kustomize/` are placeholder directories only.
- All runtime configuration MUST come from environment variables; missing required env vars MUST fail fast at startup with a clear error (Factor III).
- All logs MUST be structured JSON via `log/slog` written exclusively to `stdout` (Factor XI).
- Both Go services MUST handle `SIGINT`/`SIGTERM` gracefully (Factor IX).
- `notificationservice` MUST NOT connect to PostgreSQL; it consumes from the broker and sends email via SMTP only.
- `src/frontend/` MUST have zero Node/npm build steps, follow `DESIGN.md` tokens (`#0066cc` Action Blue, `#ffffff`/`#f5f5f7` surfaces, `#1d1d1f` ink, `SF Pro` / system-ui stack, 17px body, weights 400/600 only, no decorative gradients/shadows), and pass `antislop` + `antislop-ui` rules (no em dashes `—` in UI copy, WCAG AA contrast >= 4.5:1, loading/empty/error states, keyboard focus, mobile responsive, real click-through verification).

## Review Focus

1. **Missing or invalid required environment variables at startup** — both services must fail fast with a non-zero exit code naming the missing variable, rather than panicking later or falling back to hardcoded secrets. (Pinned in Task 2 & Task 4 config tests.)
2. **Duplicate registration or over-capacity race condition** — registering the same email twice for the same event must return `409 Conflict`, and registering when remaining seats == 0 must return `409 Conflict` atomically inside a DB transaction without publishing a phantom RabbitMQ message. (Pinned in Task 3 handler/store tests.)
3. **Invalid, expired, or missing Admin JWT** — `POST /api/admin/events` and `GET /api/admin/events` must return `401 Unauthorized` on missing, malformed, or wrong-secret JWTs. (Pinned in Task 3 auth/handler tests.)
4. **Malformed JSON message on RabbitMQ queue** — `notificationservice` must log the error and `Nack(requeue=false)` poison messages instead of crashing or infinitely requeuing. (Pinned in Task 4 consumer tests.)
5. **Graceful shutdown (`SIGTERM`) while a worker job is in-flight** — `notificationservice` must finish the current simulated-delay email send and `Ack` before exiting, rather than dropping the job mid-flight. (Pinned in Task 4 shutdown test & Task 6 live Docker Compose test.)

---

### Task 1: Repository Scaffold, Git Init, Placeholder Infra Dirs & Docker Compose Stack

**Files:**
- Create: `.gitignore`
- Create: `docker/.env.example`
- Create: `docker/docker-compose.yml`
- Create: `docker/docker-compose.prod.yml`
- Create: `kubernetes-manifests/README.md`
- Create: `helm-chart/README.md`
- Create: `kustomize/README.md`

**Interfaces:**
- Produces: Docker Compose service names (`postgres`, `rabbitmq`, `mailpit`, `registrationservice`, `notificationservice`, `frontend`), shared network `eventify-net`, and canonical environment variable names in `docker/.env.example`.

- [ ] **Step 1: Initialize Git repository and create `.gitignore`**

Initialize git in `/home/aditya/eventify` (`git init`) and create `.gitignore` ignoring `.env`, `docker/.env`, Go build binaries, and OS/editor temp files.

- [ ] **Step 2: Create placeholder directories for future DevOps labs**

Create `kubernetes-manifests/README.md`, `helm-chart/README.md`, and `kustomize/README.md` (each 3 lines stating it is a reserved placeholder for future Kubernetes/Helm/Kustomize exercises).

- [ ] **Step 3: Create `docker/.env.example`**

Define all environment variables with safe local defaults and comments:
- `APP_ENV=development`
- `LOG_LEVEL=info`
- `FRONTEND_PORT=8080`
- `REGISTRATION_PORT=8080`
- `POSTGRES_USER=eventify`, `POSTGRES_PASSWORD=eventify_dev_pass`, `POSTGRES_DB=eventify`
- `DATABASE_URL=postgres://eventify:eventify_dev_pass@postgres:5432/eventify?sslmode=disable`
- `RABBITMQ_USER=eventify`, `RABBITMQ_PASS=eventify_dev_pass`
- `BROKER_TYPE=rabbitmq`
- `BROKER_URL=amqp://eventify:eventify_dev_pass@rabbitmq:5672/`
- `BROKER_QUEUE=registration.created`
- `JWT_SECRET=change-me-dev-secret-at-least-32-chars`
- `ADMIN_EMAIL=admin@eventify.local`, `ADMIN_PASSWORD=admin1234`
- `SMTP_HOST=mailpit`, `SMTP_PORT=1025`, `SMTP_FROM=no-reply@eventify.local`
- `WORKER_HEALTH_PORT=8081`, `WORKER_SIMULATED_DELAY=2s`

- [ ] **Step 4: Create `docker/docker-compose.yml` and `docker/docker-compose.prod.yml`**

In `docker/docker-compose.yml`:
- Build contexts point to `../src/registrationservice`, `../src/notificationservice`, and `../src/frontend`.
- Backing services: `postgres:16-alpine` (with healthcheck `pg_isready`), `rabbitmq:3.13-management-alpine` (with healthcheck `rabbitmq-diagnostics -q ping`, Management UI on `:15672`), `axllent/mailpit:v1.21` (SMTP `:1025`, Web UI `:8025`).
- App services: `registrationservice` (no host port bound directly so `--scale registrationservice=N` works cleanly via `frontend`), `notificationservice` (no host port bound directly so `--scale notificationservice=N` works cleanly), `frontend` (exposes `${FRONTEND_PORT:-8080}:8080`).
- `depends_on` uses `condition: service_healthy` for `postgres` and `rabbitmq`.

In `docker/docker-compose.prod.yml`:
- Override for Factor X (Dev/Prod Parity): `restart: unless-stopped`, `deploy.replicas: 2` for `registrationservice` and `notificationservice`, `APP_ENV=production`, `LOG_LEVEL=info`, `WORKER_SIMULATED_DELAY=500ms`.

- [ ] **Step 5: Validate Compose config syntax**

Run: `docker compose -f docker/docker-compose.yml --env-file docker/.env.example config --quiet && docker compose -f docker/docker-compose.yml -f docker/docker-compose.prod.yml --env-file docker/.env.example config --quiet`
Expected: Exit code 0 with no errors.

- [ ] **Step 6: Commit**

```bash
git add .gitignore docs/ DESIGN.md docker/ kubernetes-manifests/ helm-chart/ kustomize/
git commit -m "chore: scaffold repo layout, design spec, and docker compose stack"
```

---

### Task 2: `src/registrationservice` — Config, Logger, DB Store & Admin Subcommands (`migrate`, `seed-admin`)

**Files:**
- Create: `src/registrationservice/go.mod`
- Create: `src/registrationservice/internal/config/config.go`
- Create: `src/registrationservice/internal/config/config_test.go`
- Create: `src/registrationservice/internal/db/migrations.go`
- Create: `src/registrationservice/internal/db/store.go`
- Create: `src/registrationservice/internal/db/store_test.go`

**Interfaces:**
- Produces:
  - `config.Load(mode string) (Config, error)` — validates required env vars for `"serve"`, `"migrate"`, `"seed-admin"`.
  - `db.Connect(ctx context.Context, databaseURL string, logger *slog.Logger) (*pgxpool.Pool, error)` — retries with backoff on startup.
  - `db.Migrate(ctx context.Context, pool *pgxpool.Pool) error` — idempotent SQL schema creation for `admins`, `events`, `registrations`.
  - `db.SeedAdmin(ctx context.Context, pool *pgxpool.Pool, email, password string) error` — idempotent bcrypt-hashed admin upsert.
  - `db.Store` interface & `db.PostgresStore` implementation:
    - `GetAdminByEmail(ctx context.Context, email string) (Admin, error)`
    - `ListEvents(ctx context.Context) ([]Event, error)`
    - `CreateEvent(ctx context.Context, input CreateEventInput) (Event, error)`
    - `ListRegistrationsByEvent(ctx context.Context, eventID int64) ([]Registration, error)`
    - `CreateRegistration(ctx context.Context, eventID int64, name, email string) (Registration, Event, error)` (returns `ErrNotFound`, `ErrEventFull`, or `ErrAlreadyRegistered`).

- [ ] **Step 1: Write failing config tests in `src/registrationservice/internal/config/config_test.go`**

Test `TestLoadServeRequiresEnvVars` (missing `DATABASE_URL`, `BROKER_URL`, `JWT_SECRET` each return an error naming the var), `TestLoadServeSuccess` (valid env populates `Config` with default `PORT=8080`, `BROKER_TYPE=rabbitmq`, `BROKER_QUEUE=registration.created`), and `TestLoadSeedAdminRequiresCredentials` (missing `ADMIN_EMAIL` / `ADMIN_PASSWORD` fails fast).

- [ ] **Step 2: Create `go.mod` and implement `internal/config/config.go`**

Define `Config` struct and `Load(mode string) (Config, error)` reading strictly from `os.Getenv`.

- [ ] **Step 3: Implement `internal/db/migrations.go` and `internal/db/store.go` with unit tests**

- `migrations.go`: Idempotent `CREATE TABLE IF NOT EXISTS` for `admins`, `events`, and `registrations` with `UNIQUE (event_id, attendee_email)` and `CHECK (capacity > 0)`.
- `store.go`: `PostgresStore` using `pgx/v5/pgxpool`. `CreateRegistration` runs in a transaction with `SELECT ... FOR UPDATE` on the event row, counts existing registrations, returns `ErrEventFull` when full, and maps Postgres unique violation (`23505`) to `ErrAlreadyRegistered`.
- `store_test.go`: Test SQL validation helpers / password hashing & verification helper (`VerifyPassword`).

- [ ] **Step 4: Run tests inside Docker `golang:1.24-alpine`**

Run: `docker run --rm -v "$PWD/src/registrationservice:/app" -w /app golang:1.24-alpine sh -c "go mod tidy && go test -v ./..."`
Expected: PASS for all config and db tests.

- [ ] **Step 5: Commit**

```bash
git add src/registrationservice/
git commit -m "feat(registrationservice): add env config, db schema migrations, and postgres store"
```

---

### Task 3: `src/registrationservice` — Pluggable Broker (`EventPublisher`), JWT Auth, HTTP API & Dockerfile

**Files:**
- Create: `src/registrationservice/internal/auth/jwt.go`
- Create: `src/registrationservice/internal/auth/jwt_test.go`
- Create: `src/registrationservice/internal/mq/publisher.go`
- Create: `src/registrationservice/internal/mq/rabbitmq.go`
- Create: `src/registrationservice/internal/mq/publisher_test.go`
- Create: `src/registrationservice/internal/httpapi/server.go`
- Create: `src/registrationservice/internal/httpapi/server_test.go`
- Create: `src/registrationservice/cmd/server/main.go`
- Create: `src/registrationservice/Dockerfile`

**Interfaces:**
- Consumes: `config.Load`, `db.Connect`, `db.Migrate`, `db.SeedAdmin`, `db.Store`.
- Produces:
  - `mq.RegistrationCreatedEvent` JSON contract (`registration_id`, `event_id`, `event_title`, `event_date`, `attendee_name`, `attendee_email`, `registered_at`).
  - `mq.EventPublisher` interface (`PublishRegistrationCreated(ctx context.Context, evt RegistrationCreatedEvent) error`, `Close() error`) and `mq.NewPublisher(ctx, brokerType, brokerURL, queueName, logger)` factory.
  - HTTP endpoints on `:$PORT`:
    - `GET /healthz` → `200 {"status":"ok","hostname":"<hostname>"}`
    - `GET /api/events` → `200` JSON list of events with `registered_count` and `remaining_seats`
    - `POST /api/events/{id}/registrations` → `202` JSON registration receipt (publishes `RegistrationCreatedEvent`)
    - `POST /api/admin/login` → `200 {"token":"<jwt>","email":"<email>"}`
    - `POST /api/admin/events` (Bearer JWT) → `201` created event
    - `GET /api/admin/events` (Bearer JWT) → `200` events with registrations list
  - All responses include `X-Handled-By: <hostname>` header.
  - Multi-stage `Dockerfile` (`golang:1.24-alpine` → `alpine:3.21` with `ca-certificates` and non-root user).

- [ ] **Step 1: Write failing tests for JWT auth (`jwt_test.go`), broker factory (`publisher_test.go`), and HTTP API (`server_test.go`)**

- `jwt_test.go`: `TestGenerateAndParseToken`, `TestRejectWrongSecret`, `TestRejectExpiredToken`.
- `publisher_test.go`: `TestNewPublisherUnsupportedBrokerType` returns clear error naming unsupported broker type.
- `server_test.go` (using in-memory mock `db.Store` and mock `mq.EventPublisher`):
  - `TestListEventsIncludesHostnameHeader`
  - `TestRegisterSuccessPublishesEventAndReturns202`
  - `TestRegisterDuplicateEmailReturns409AndDoesNotPublish`
  - `TestRegisterFullEventReturns409AndDoesNotPublish`
  - `TestAdminCreateEventRequiresValidJWT` (missing token → 401, bad token → 401, valid token → 201)
  - `TestAdminLoginReturnsValidJWT`

- [ ] **Step 2: Implement `internal/auth/jwt.go`, `internal/mq/publisher.go`, `internal/mq/rabbitmq.go`, `internal/httpapi/server.go`, and `cmd/server/main.go`**

- `cmd/server/main.go`: Dispatches `serve` (default), `migrate`, `seed-admin`; configures `slog.NewJSONHandler(os.Stdout, ...)`; handles `SIGINT`/`SIGTERM` with 10s graceful `http.Server.Shutdown`.
- `Dockerfile`: Multi-stage build producing `/usr/local/bin/registrationservice` running as non-root user.

- [ ] **Step 3: Run tests and verify Docker build**

Run: `docker run --rm -v "$PWD/src/registrationservice:/app" -w /app golang:1.24-alpine sh -c "go mod tidy && go test -v ./..." && docker build -t eventify-registrationservice:test src/registrationservice`
Expected: All tests PASS and Docker image builds cleanly.

- [ ] **Step 4: Commit**

```bash
git add src/registrationservice/
git commit -m "feat(registrationservice): add jwt auth, pluggable publisher, http api, and dockerfile"
```

---

### Task 4: `src/notificationservice` — Config, Pluggable Consumer (RabbitMQ), SMTP Mailer, Graceful Shutdown & Dockerfile

**Files:**
- Create: `src/notificationservice/go.mod`
- Create: `src/notificationservice/internal/config/config.go`
- Create: `src/notificationservice/internal/config/config_test.go`
- Create: `src/notificationservice/internal/mailer/smtp.go`
- Create: `src/notificationservice/internal/mailer/smtp_test.go`
- Create: `src/notificationservice/internal/mq/consumer.go`
- Create: `src/notificationservice/internal/mq/rabbitmq.go`
- Create: `src/notificationservice/internal/mq/consumer_test.go`
- Create: `src/notificationservice/cmd/worker/main.go`
- Create: `src/notificationservice/Dockerfile`

**Interfaces:**
- Consumes: `RegistrationCreatedEvent` JSON message schema produced by `registrationservice`.
- Produces:
  - `config.Load() (Config, error)` — validates `BROKER_URL`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, optional `WORKER_SIMULATED_DELAY` (default `2s`), `WORKER_HEALTH_PORT` (default `8081`).
  - `mailer.Mailer` interface (`SendRegistrationConfirmation(ctx context.Context, evt mq.RegistrationCreatedEvent) error`) + `mailer.SMTPMailer`.
  - `mq.EventConsumer` interface (`Consume(ctx context.Context, handler func(context.Context, RegistrationCreatedEvent) error) error`, `Close() error`) + `mq.NewConsumer(...)` factory.
  - `GET /healthz` on `:$WORKER_HEALTH_PORT` returning `200 {"status":"ok","hostname":"<hostname>"}`.
  - Multi-stage `Dockerfile` (`golang:1.24-alpine` → `alpine:3.21`, non-root user).

- [ ] **Step 1: Write failing tests for config, mailer formatting, poison message handling, and graceful shutdown**

- `config_test.go`: `TestLoadRequiresEnvVars` (missing `BROKER_URL`, `SMTP_HOST` fail fast), `TestLoadParsesSimulatedDelay`.
- `smtp_test.go`: `TestBuildConfirmationMessageContainsEventAndRegistrationID` (verifies RFC 5322 headers `From`, `To`, `Subject` and body content).
- `consumer_test.go`:
  - `TestNewConsumerUnsupportedBrokerType`
  - `TestProcessDeliveryInvalidJSONNacksWithoutRequeue` (Review Focus #4)
  - `TestProcessDeliveryValidMessageFinishesInFlightDuringCancelAndAcks` (Review Focus #5)

- [ ] **Step 2: Implement config, SMTP mailer, RabbitMQ consumer (`prefetch=1`, manual Ack/Nack, graceful drain on context cancel), `cmd/worker/main.go`, and `Dockerfile`**

- `rabbitmq.go`: Startup connect with retry/backoff; declares durable queue; sets `Qos(1, 0, false)`; on `ctx.Done()`, cancels consumer tag so RabbitMQ stops sending new deliveries, waits for the currently in-flight handler (including simulated delay + SMTP send) to finish and `Ack`, then closes channel and connection cleanly.

- [ ] **Step 3: Run tests and verify Docker build**

Run: `docker run --rm -v "$PWD/src/notificationservice:/app" -w /app golang:1.24-alpine sh -c "go mod tidy && go test -v ./..." && docker build -t eventify-notificationservice:test src/notificationservice`
Expected: All tests PASS and Docker image builds cleanly.

- [ ] **Step 4: Commit**

```bash
git add src/notificationservice/
git commit -m "feat(notificationservice): add pluggable consumer, smtp mailer, graceful shutdown, and dockerfile"
```

---

### Task 5: `src/frontend` — Nginx Reverse Proxy/LB & Static GUI (`antislop-ui` + `DESIGN.md`)

**Files:**
- Create: `src/frontend/Dockerfile`
- Create: `src/frontend/nginx.conf`
- Create: `src/frontend/public/style.css`
- Create: `src/frontend/public/index.html`
- Create: `src/frontend/public/admin.html`
- Create: `src/frontend/public/app.js`
- Create: `src/frontend/public/admin.js`

**Interfaces:**
- Consumes: `registrationservice` HTTP API (`/api/events`, `/api/events/{id}/registrations`, `/api/admin/login`, `/api/admin/events`) and `X-Handled-By` response header.
- Produces:
  - `GET /` (User GUI): view open events with live remaining seats, register with Name + Email (no login), immediate confirmation feedback showing registration ID, replica hostname (`X-Handled-By`), and link to check Mailpit inbox (`http://localhost:8025`).
  - `GET /admin` (Admin GUI): stateless JWT login form (token stored in `sessionStorage`), create-event form, and live events + attendees table.
  - `/api/*` reverse proxy to `http://registrationservice:8080` using `resolver 127.0.0.11 valid=5s;` and variable upstream so Docker Compose `--scale registrationservice=N` distributes traffic live without restarting Nginx.

**UI Design Direction (`DESIGN.md` + `antislop-ui`, mode: `during`):**
- **Three Dials:** `ENERGY 1` (Calm, editorial precision), `RHYTHM 2` (Balanced: dark global nav `#000000` + light hero band `#f5f5f7` + white `#ffffff` structured utility grid), `MOTION 1` (Hover & active `scale(0.95)` micro-interaction only; zero endless loops; honors `prefers-reduced-motion`).
- **Palette & Contrast:** `#ffffff` canvas, `#f5f5f7` parchment band, `#000000` 44px global nav, `#1d1d1f` primary ink, `#525257` secondary text (WCAG AA >= 7:1 on white, safer than `#7a7a7a` which is 4.24:1), `#0066cc` Action Blue reserved strictly for primary pill CTAs and links, `#0071e3` 2px `:focus-visible` ring, `#e0e0e0` 1px card hairlines. Zero gradients, zero card shadows, zero decorative emoji, zero em dashes (`—`).
- **States & Semantics (R-27, R-32, R-39, R-03):** Dedicated loading, empty (with clear cause + next action), and error (with retry button) states on both pages; semantic landmarks (`header`, `nav`, `main`, `footer`); visible `<label>` for every input; honest placeholders (`Your full name`, `you@example.com`); minimum 44px tap targets; responsive single-column mobile layout with zero horizontal overflow.

- [ ] **Step 1: Create `src/frontend/nginx.conf` and `src/frontend/Dockerfile`**

Configure Nginx on port `8080` (non-root compatible) with `resolver 127.0.0.11 valid=5s;`, `location /api/` proxying to `$api_upstream` (`http://registrationservice:8080`), `/admin` serving `admin.html`, and `/` serving `index.html`.

- [ ] **Step 2: Create `src/frontend/public/style.css`, `index.html`, `admin.html`, `app.js`, and `admin.js`**

Build both pages cleanly following every `DESIGN.md` token and `antislop-ui` requirement above.

- [ ] **Step 3: Build `src/frontend` Docker image and verify Nginx config**

Run: `docker build -t eventify-frontend:test src/frontend && docker run --rm eventify-frontend:test nginx -t`
Expected: `nginx: configuration file /etc/nginx/nginx.conf test is successful`.

- [ ] **Step 4: Commit**

```bash
git add src/frontend/
git commit -m "feat(frontend): add nginx load balancer and minimal user/admin gui"
```

---

### Task 6: Live End-to-End Verification, UI Click-Through & DevOps 12-Factor Playbook

**Files:**
- Create: `README.md`
- Create: `docs/12-factor-lab.md`

- [ ] **Step 1: Write `README.md` and `docs/12-factor-lab.md`**

- `README.md`: Quickstart (`cp docker/.env.example docker/.env`, `docker compose up -d --build`, `migrate`, `seed-admin`, open `http://localhost:8080`, `/admin`, RabbitMQ `:15672`, Mailpit `:8025`).
- `docs/12-factor-lab.md`: Concrete DevOps verification playbook covering **all 12 Factors (I–XII)** with exact `docker compose` commands, expected outputs, and what each experiment proves (including scaling API + worker, config swap without rebuild, `SIGTERM` graceful shutdown vs `SIGKILL` requeue, JSON log filtering, and one-off admin tasks).

- [ ] **Step 2: Boot the full stack with Docker Compose and run Factor XII one-off commands**

Run:
```bash
cp docker/.env.example docker/.env
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --build
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice migrate
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice seed-admin
```
Expected: All containers healthy; migrations and admin seed succeed idempotently.

- [ ] **Step 3: Run live end-to-end functional & 12-Factor experiments**

Verify via HTTP requests & Docker commands:
1. Admin login (`POST /api/admin/login`) returns JWT; creating an event (`POST /api/admin/events`) returns `201`.
2. User registration (`POST /api/events/1/registrations`) returns `202` with `X-Handled-By`; duplicate email returns `409`.
3. Wait 3s → query Mailpit API (`GET http://localhost:8025/api/v1/messages`) and confirm confirmation email arrived!
4. Scale `registrationservice=2` and `notificationservice=2` → verify `X-Handled-By` rotates across 2 hostnames while the same Admin JWT continues working (Factor VI & VIII).
5. Verify structured JSON logs on `stdout` (`docker compose logs --tail=10 registrationservice notificationservice`).

- [ ] **Step 4: Verify UI in real browser (antislop R-35 click-through)**

Use the `browser` subagent to open `http://localhost:8080` and `http://localhost:8080/admin`, test desktop + mobile widths, click through login, event creation, event listing, user registration, validation states, console errors, and confirm zero broken links/controls.

- [ ] **Step 5: Tear down temporary test images, verify `git status`, and commit docs**

```bash
docker rmi eventify-registrationservice:test eventify-notificationservice:test eventify-frontend:test 2>/dev/null || true
git add README.md docs/12-factor-lab.md
git commit -m "docs: add quickstart readme and 12-factor devops verification playbook"
```
