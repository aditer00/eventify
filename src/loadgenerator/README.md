# loadgenerator

Lightweight Go load generator for simulating concurrent event registrations against `frontend` (Factor VIII Concurrency & Factor IX Disposability testing).

## Environment Variables (Factor III)
| Variable | Default | Description |
|---|---|---|
| `FRONTEND_ADDR` | `http://frontend:8080` | Target frontend URL |
| `LOAD_USERS` | `3` | Number of concurrent virtual workers |
| `LOAD_INTERVAL` | `1s` | Delay between requests per worker |
| `LOAD_MAX_REQUESTS` | `0` | Stop after N total requests (`0` = run until stopped) |

## Usage with Docker Compose
```bash
# Run continuously with the loadtest profile
docker compose -f docker/docker-compose.yml --env-file docker/.env --profile loadtest up -d --build loadgenerator

# Or run a bounded burst of 15 registrations and exit
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm -e LOAD_MAX_REQUESTS=15 loadgenerator
```
