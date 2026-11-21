# frontend

Nginx static web UI and reverse proxy / load balancer for Eventify.

## Responsibilities
- Serves static user GUI (`/`) and admin console (`/admin`) styled from root `DESIGN.md`.
- Proxies `/api/*` to `http://registrationservice:8080` using Docker's embedded DNS resolver (`127.0.0.11 valid=5s`) so horizontal scaling works without restarting Nginx.
- Exposes `GET /healthz` for liveness checks and streams access/error logs to `stdout`/`stderr` (Factor XI).

## Build & Verify
```bash
docker build -t eventify/frontend:local .
docker run --rm eventify/frontend:local nginx -t
```
