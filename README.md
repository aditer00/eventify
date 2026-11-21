# Eventify — 12-Factor App Go Microservices Lab

A DevOps-focused learning lab demonstrating all **12-Factor App** principles on a Go microservices event registration system running on Docker Compose.

## Architecture

- **`src/frontend`** — Nginx serving static HTML/CSS/JS (`/` for attendees, `/admin` for admin) and reverse-proxying `/api/*` to `registrationservice` using Docker DNS resolution.
- **`src/registrationservice`** — Go HTTP API (`serve`) plus one-off admin subcommands (`migrate`, `seed-admin`). Connects to PostgreSQL and publishes `registration.created` events through a pluggable `EventPublisher` interface (`BROKER_TYPE=rabbitmq`).
- **`src/notificationservice`** — Go async worker consuming `registration.created` through a pluggable `EventConsumer` interface and sending confirmation emails over SMTP (`SMTP_HOST:SMTP_PORT`).
- **`src/loadgenerator`** — Lightweight Go load generator (enabled via `--profile loadtest`) to simulate concurrent registrations for horizontal scaling and graceful shutdown experiments.
- **Backing services (`docker/docker-compose.yml`)** — PostgreSQL 16, RabbitMQ 3.13 (Management UI `:15672`), and Mailpit (SMTP `:1025`, Web UI `:8025`).
- **Reserved infra directories** — `kubernetes-manifests/`, `helm-chart/`, `kustomize/`, `terraform/`, `istio-manifests/`, and `release/` are scaffolded (matching `GoogleCloudPlatform/microservices-demo` layout) for future DevOps exercises.

## Quickstart

```bash
# 1. Copy environment config template (Factor III)
cp docker/.env.example docker/.env

# 2. Build immutable images and start the stack (Factor II, V)
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --build

# 3. Run one-off admin processes (Factor XII)
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice migrate
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice seed-admin
```

### Local URLs

| Interface | URL | Notes |
|---|---|---|
| User Events GUI | http://localhost:8080 | View open events & register without login |
| Admin Console | http://localhost:8080/admin | Default seed: `admin@eventify.local` / `admin1234` |
| Mailpit Inbox | http://localhost:8025 | Inspect async confirmation emails |
| RabbitMQ UI | http://localhost:15672 | Default login: `eventify` / `eventify_dev_pass` |

## 12-Factor DevOps Experiments

See [docs/12-factor-lab.md](docs/12-factor-lab.md) for step-by-step commands to verify every single factor (I–XII), including live horizontal scaling, config swaps without rebuilds, graceful `SIGTERM` shutdown vs `SIGKILL` requeue, and structured JSON log filtering.
