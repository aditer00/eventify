# Deployment Guide

This guide covers all supported Docker Compose deployment modes for Eventify.

## Prerequisites
- Docker Engine 24+
- Docker Compose v2+

## 1. Local Development Deployment

```bash
# Create local env file (gitignored)
cp docker/.env.example docker/.env

# Build images and start all services
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --build

# Run one-off schema migration and admin bootstrap (Factor XII)
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice migrate
docker compose -f docker/docker-compose.yml --env-file docker/.env run --rm registrationservice seed-admin

# Check container health
docker compose -f docker/docker-compose.yml --env-file docker/.env ps
```

## 2. Production-Like Deployment (Factor X: Dev/Prod Parity)

Uses the exact same built images and backing service engines with `restart: unless-stopped`, `APP_ENV=production`, and 2 replicas each for `registrationservice` and `notificationservice`:

```bash
docker compose -f docker/docker-compose.yml -f docker/docker-compose.prod.yml --env-file docker/.env up -d --no-build
```

## 3. Manual Horizontal Scaling (Factor VIII)

Scale API and worker processes independently at runtime without rebuilding or restarting Nginx:

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build --scale registrationservice=3 --scale notificationservice=3
```

## 4. Running the Load Generator (`--profile loadtest`)

Generate synthetic event registrations to observe load balancing (`X-Handled-By`) and parallel worker processing:

```bash
# Bounded burst of 12 registrations
docker compose -f docker/docker-compose.yml --env-file docker/.env --profile loadtest run --rm -e LOAD_USERS=3 -e LOAD_MAX_REQUESTS=12 loadgenerator

# Or run continuously in the background
docker compose -f docker/docker-compose.yml --env-file docker/.env --profile loadtest up -d --build loadgenerator
```

## 5. Updating Runtime Config Without Rebuilding (Factor III & V)

Edit `docker/.env` (for example, `WORKER_SIMULATED_DELAY=5s` or `LOG_LEVEL=debug`) and recreate only the affected service:

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env up -d --no-build notificationservice
```

## 6. Stopping & Cleaning Up

```bash
# Stop containers (preserves PostgreSQL data volume)
docker compose -f docker/docker-compose.yml --env-file docker/.env down

# Stop containers and remove all volumes (full reset)
docker compose -f docker/docker-compose.yml --env-file docker/.env down -v
```
