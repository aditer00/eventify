# notificationservice

Decoupled Go async worker that consumes `registration.created` events and delivers confirmation emails over SMTP.

## Environment Variables (Factor III)
| Variable | Required | Default | Description |
|---|---|---|---|
| `BROKER_URL` | Yes | - | Message broker URL (RabbitMQ AMQP) |
| `BROKER_TYPE` | No | `rabbitmq` | Broker adapter selector |
| `BROKER_QUEUE` | No | `registration.created` | Queue to consume |
| `SMTP_HOST` | Yes | - | SMTP server hostname (`mailpit` locally) |
| `SMTP_PORT` | No | `1025` | SMTP server port |
| `SMTP_FROM` | No | `no-reply@eventify.local` | Sender email address |
| `WORKER_SIMULATED_DELAY` | No | `2s` | Artificial processing delay for scaling & shutdown tests |
| `WORKER_HEALTH_PORT` | No | `8081` | Port serving `GET /healthz` |
| `LOG_LEVEL` | No | `info` | `debug`, `info`, `warn`, `error` |

## Test & Build
```bash
docker run --rm -v "$PWD:/app" -w /app golang:1.24-alpine go test -v ./...
docker build -t eventify/notificationservice:local .
```
