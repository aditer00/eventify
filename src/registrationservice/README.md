# registrationservice

Go HTTP API and one-off admin CLI for managing events and attendee registrations.

## Modes (Factor XII)
- `serve` (default): Runs the stateless HTTP API on `:$PORT`.
- `migrate`: Applies idempotent PostgreSQL schema migrations.
- `seed-admin`: Creates or updates the bootstrap admin account.

## Environment Variables (Factor III)
| Variable | Required | Default | Description |
|---|---|---|---|
| `DATABASE_URL` | Yes | - | PostgreSQL connection string |
| `BROKER_URL` | `serve` | - | Message broker URL (RabbitMQ AMQP) |
| `BROKER_TYPE` | No | `rabbitmq` | Broker adapter selector |
| `BROKER_QUEUE` | No | `registration.created` | Target queue name |
| `JWT_SECRET` | `serve` | - | Signing key for stateless admin JWTs |
| `PORT` | No | `8080` | Self-bound HTTP port |
| `LOG_LEVEL` | No | `info` | `debug`, `info`, `warn`, `error` |
| `ADMIN_EMAIL` | `seed-admin` | - | Bootstrap admin email |
| `ADMIN_PASSWORD` | `seed-admin` | - | Bootstrap admin password |

## Test & Build
```bash
docker run --rm -v "$PWD:/app" -w /app golang:1.24-alpine go test -v ./...
docker build -t eventify/registrationservice:local .
```
