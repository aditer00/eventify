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

## 6. Deploying on Kubernetes

Eventify uses the **exact same immutable container images** on Kubernetes (`src/frontend` automatically detects CoreDNS from `/etc/resolv.conf` at container startup).

```bash
# 1. Build images (and load into Kind/Minikube/k3s if running locally)
docker compose -f docker/docker-compose.yml --env-file docker/.env.example --profile loadtest build

# 2. Apply manifests (Namespace, ConfigMap, Secret, Postgres, RabbitMQ, Mailpit, Bootstrap Job, Apps)
kubectl apply -f kubernetes-manifests/

# 3. Verify bootstrap Job (migrate + seed-admin) and Pods
kubectl -n eventify wait --for=condition=complete job/eventify-db-bootstrap --timeout=120s
kubectl -n eventify get pods,svc

# 4. Port-forward frontend to http://localhost:8080
kubectl -n eventify port-forward svc/frontend 8080:80
```

See [kubernetes-manifests/README.md](../kubernetes-manifests/README.md) for Kind/Minikube/k3s image loading, scaling, and optional load-test `Job` instructions.

## 7. Stopping & Cleaning Up (Docker Compose)

```bash
# Stop containers (preserves PostgreSQL data volume)
docker compose -f docker/docker-compose.yml --env-file docker/.env down

# Stop containers and remove all volumes (full reset)
docker compose -f docker/docker-compose.yml --env-file docker/.env down -v
```
