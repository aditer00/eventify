# Eventify: 12-Factor App DevOps Verification Playbook

Hands-on experiments to verify each of the 12 Factors in this repository using Docker Compose.

---

## I. Codebase
*One codebase tracked in revision control, many deploys.*

- Inspect `git log --oneline` and notice all services (`src/frontend`, `src/registrationservice`, `src/notificationservice`, `src/loadgenerator`) live in one tracked repo, while environment-specific behavior is controlled purely by `docker/.env` and Compose overrides (`docker/docker-compose.prod.yml`).

## II. Dependencies
*Explicitly declare and isolate dependencies.*

- Each Go service declares its own `go.mod` + `go.sum` and compiles inside a multi-stage `Dockerfile` (`golang:1.24-alpine` -> `alpine:3.21`).
- Verify zero host Go dependency:
  ```bash
  docker compose -f docker/docker-compose.yml --env-file docker/.env build
  ```

## III. Config
*Store config in the environment.*

1. **Fail-fast check:** Run `registrationservice` without `JWT_SECRET`:
   ```bash
   docker run --rm -e DATABASE_URL=postgres://x -e BROKER_URL=amqp://x eventify/registrationservice:local
   ```
   Expected: exits immediately with code 1 and JSON error naming `JWT_SECRET`.
2. **Runtime config swap without rebuild:** Edit `WORKER_SIMULATED_DELAY=5s` in `docker/.env` and restart only the worker:
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build notificationservice
   docker compose -f docker/docker-compose.yml --env-file docker/.env logs --tail=5 notificationservice
   ```
   Expected: `simulated_delay: "5s"` in startup log without rebuilding the image.

## IV. Backing Services
*Treat backing services as attached resources.*

- PostgreSQL (`DATABASE_URL`), RabbitMQ (`BROKER_TYPE=rabbitmq` + `BROKER_URL`), and Mailpit SMTP (`SMTP_HOST=mailpit`, `SMTP_PORT=1025`) are attached purely via env vars.
- Swapping Mailpit to a real SMTP relay (e.g., SendGrid/SES) requires changing only `SMTP_HOST`, `SMTP_PORT`, and `SMTP_FROM`.
- Swapping RabbitMQ to Kafka or GCP Pub/Sub is isolated behind `EventPublisher` (`src/registrationservice/internal/mq/publisher.go`) and `EventConsumer` (`src/notificationservice/internal/mq/consumer.go`).

## V. Build, Release, Run
*Strictly separate build and run stages.*

```bash
# Build stage (immutable images)
docker compose -f docker/docker-compose.yml --env-file docker/.env build

# Run stage (no rebuild, combine image + env)
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build
```

## VI. Processes
*Execute the app as one or more stateless processes.*

1. Scale `registrationservice` to 3 replicas:
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build --scale registrationservice=3
   ```
2. Sign in at `http://localhost:8080/admin`, create several events, and click **Refresh List** repeatedly.
3. Observe the **API replica** hostname rotating across 3 container IDs while your Admin JWT continues working seamlessly (no sticky sessions, no in-memory state).

## VII. Port Binding
*Export services via port binding.*

- `registrationservice` self-hosts Go `net/http` bound to `$PORT` (default `8080`).
- `notificationservice` self-hosts `/healthz` bound to `$WORKER_HEALTH_PORT` (default `8081`).
- Neither requires an external application server.

## VIII. Concurrency
*Scale out via the process model.*

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build --scale registrationservice=3 --scale notificationservice=3
```

- Open RabbitMQ Management UI (`http://localhost:15672`, queue `registration.created`) and verify **3 active consumers** with `prefetch=1`.
- Trigger a registration burst using `src/loadgenerator`:
  ```bash
  docker compose -f docker/docker-compose.yml --env-file docker/.env --profile loadtest run --rm -e LOAD_USERS=3 -e LOAD_MAX_REQUESTS=12 loadgenerator
  ```
- Observe `loadgenerator` logs showing `post_handled_by` rotating across API replicas, and `notificationservice` logs showing different worker hostnames sending confirmation emails in parallel.

## IX. Disposability
*Maximize robustness with fast startup and graceful shutdown.*

1. Set `WORKER_SIMULATED_DELAY=5s` in `docker/.env` and restart `notificationservice`:
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build notificationservice
   ```
2. **Graceful shutdown (`SIGTERM`):** Register a user, then immediately run:
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env stop notificationservice
   ```
   Check logs and Mailpit (`http://localhost:8025`):
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env logs --tail=15 notificationservice
   ```
   The worker finishes the in-flight 5s job, sends the email, acks RabbitMQ, and exits cleanly.
3. **Crash resilience (`SIGKILL`):** Start 2 workers, submit a registration, and immediately kill the worker that picked it up (`docker kill -s SIGKILL <container>`):
   ```bash
   docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build --scale notificationservice=2
   ```
   RabbitMQ detects the unacked delivery and immediately redelivers it to the surviving worker.

## X. Dev/Prod Parity
*Keep development, staging, and production as similar as possible.*

Run the prod-like overlay using the **exact same images and backing service engines**:

```bash
docker compose -f docker/docker-compose.yml -f docker/docker-compose.prod.yml --env-file docker/.env up -d --no-build
```

## XI. Logs
*Treat logs as event streams.*

- Both Go services write structured JSON via `log/slog` exclusively to `stdout` (zero log files on disk).
- Stream and filter logs:
  ```bash
  docker compose -f docker/docker-compose.yml --env-file docker/.env logs -f registrationservice notificationservice
  ```

## XII. Admin Processes
*Run admin/management tasks as one-off processes.*

Run schema migrations and admin seeding using the exact same release image and environment config as the running API:

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice migrate
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice seed-admin
```
