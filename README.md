# Eventify

**Eventify** is a cloud-native event registration microservices demo built in Go to practice and verify all **12-Factor App** principles from a DevOps perspective. Attendees can browse open events and register without creating an account, receiving asynchronous email confirmations, while admins manage events using stateless JWT authentication.

## Architecture

**Eventify** is composed of 4 application services and 3 attached backing services running on Docker Compose:

```mermaid
flowchart LR
  Browser["Browser (User / Admin)"] --> Frontend["frontend (Nginx :8080)"]
  LoadGen["loadgenerator (Go, optional)"] --> Frontend
  Frontend -- "/api/*" --> RegAPI["registrationservice (Go, scalable)"]
  RegAPI --> Postgres["PostgreSQL 16"]
  RegAPI -- "registration.created" --> RabbitMQ["RabbitMQ 3.13 (:15672)"]
  RabbitMQ --> Worker["notificationservice (Go, scalable)"]
  Worker -- "SMTP :1025" --> Mailpit["Mailpit (:8025)"]
```

| Service | Language | Description |
|---|---|---|
| [frontend](src/frontend) | Nginx / HTML / JS | Serves the user event portal (`/`) and admin console (`/admin`), and load-balances `/api/*` across `registrationservice` replicas via Docker DNS. |
| [registrationservice](src/registrationservice) | Go | Stateless HTTP API (`serve`) for events, admin JWT login, and attendee registrations, plus one-off admin subcommands (`migrate`, `seed-admin`). |
| [notificationservice](src/notificationservice) | Go | Decoupled async worker consuming `registration.created` messages from RabbitMQ and sending confirmation emails over SMTP. |
| [loadgenerator](src/loadgenerator) | Go | Optional traffic generator (`--profile loadtest`) that continuously registers synthetic attendees for scaling and disposability experiments. |

### Backing Services (Factor IV)
- **PostgreSQL 16** — Persistent store for `admins`, `events`, and `registrations`.
- **RabbitMQ 3.13** — Durable message queue (`registration.created`) with Management UI on `:15672`.
- **Mailpit** — Local SMTP server (`:1025`) with Web Inbox UI on `:8025` for inspecting confirmation emails.

## Quickstart (Docker Compose)

1. Ensure you have **Docker** and **Docker Compose** installed (no host Go or Node.js toolchain is required).
2. Create your local environment configuration from the template:
   ```bash
   cp docker/.env.example docker/.env
   ```
3. Build the immutable images and start all services:
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --build
   ```
4. Run the one-off database migration and admin seed processes (Factor XII):
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice migrate
   docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice seed-admin
   ```
5. Open the interfaces in your browser:
   - **User Events Portal:** http://localhost:8080
   - **Admin Console:** http://localhost:8080/admin (`admin@eventify.local` / `admin1234`)
   - **Mailpit Inbox:** http://localhost:8025
   - **RabbitMQ Management UI:** http://localhost:15672 (`eventify` / `eventify_dev_pass`)

### Cleanup
```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env down -v
```

## Additional deployment options

- **Kubernetes (`kubernetes-manifests/`):** Deploy the exact same container images on Kind, Minikube, k3s, or managed Kubernetes with ConfigMap/Secret, StatefulSet Postgres, Readiness/Liveness probes, and a one-off `Job` for Factor XII migrations (see [Kubernetes Manifests Guide](kubernetes-manifests/README.md)).
- **Production-like Docker Compose (Factor X):** Run with multi-replica overrides and restart policies via `docker/docker-compose.prod.yml` (see [Deployment Guide](docs/deployment-guide.md)).
- **Load testing (`--profile loadtest`):** Trigger synthetic registration bursts using `src/loadgenerator` (see [Deployment Guide](docs/deployment-guide.md)).
- **Future IaC & packaging labs (placeholders):**
  - [helm-chart/](helm-chart/README.md)
  - [kustomize/](kustomize/README.md)
  - [terraform/](terraform/README.md)
  - [release/](release/README.md)

## Documentation

- [Purpose & Design Philosophy](docs/purpose.md) — Why Eventify exists and its 12-Factor focus.
- [Deployment Guide](docs/deployment-guide.md) — Running dev, prod-like, scaled, and load-tested stacks with Docker Compose.
- [12-Factor App Verification Playbook](docs/12-factor-lab.md) — Hands-on DevOps experiments for every factor (I–XII).
- [Development Guide](docs/development-guide.md) — Running Go unit tests in Docker, building individual services, and swapping message brokers.

## License

This project is licensed under the MIT License. See [LICENSE.md](LICENSE.md) for details.
