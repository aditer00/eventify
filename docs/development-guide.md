# Development Guide

Eventify is designed so you can develop, test, and build every microservice using only Docker (no host Go toolchain required, honoring Factor II).

## Running Unit Tests

Run each Go service's test suite inside `golang:1.24-alpine`:

```bash
# registrationservice
docker run --rm -u "$(id -u):$(id -g)" -e GOCACHE=/tmp/go-build -e GOMODCACHE=/tmp/go-mod \
  -v "$PWD/src/registrationservice:/app" -w /app golang:1.24-alpine go test -v ./...

# notificationservice
docker run --rm -u "$(id -u):$(id -g)" -e GOCACHE=/tmp/go-build -e GOMODCACHE=/tmp/go-mod \
  -v "$PWD/src/notificationservice:/app" -w /app golang:1.24-alpine go test -v ./...

# loadgenerator
docker run --rm -u "$(id -u):$(id -g)" -e GOCACHE=/tmp/go-build \
  -v "$PWD/src/loadgenerator:/app" -w /app golang:1.24-alpine go test -v ./...
```

## Validating Frontend Nginx Config

```bash
docker build -t eventify/frontend:local src/frontend
docker run --rm eventify/frontend:local nginx -t
```

## Swapping the Message Broker (RabbitMQ -> Kafka / GCP Pub/Sub)

Broker integration is isolated behind two thin interfaces:
- Publisher: `src/registrationservice/internal/mq/publisher.go` (`EventPublisher`)
- Consumer: `src/notificationservice/internal/mq/consumer.go` (`EventConsumer`)

To add a new broker (e.g. `kafka` or `pubsub`):
1. Implement `EventPublisher` in `src/registrationservice/internal/mq/<broker>.go` and register the new `case` in `NewPublisher`.
2. Implement `EventConsumer` in `src/notificationservice/internal/mq/<broker>.go` and register the new `case` in `NewConsumer`.
3. Set `BROKER_TYPE=<broker>` and `BROKER_URL=<endpoint>` in `docker/.env` and rebuild the two Go services. HTTP handlers, PostgreSQL logic, and the SMTP mailer require zero changes.

## Viewing Structured Logs (Factor XI)

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env logs -f registrationservice notificationservice
```
