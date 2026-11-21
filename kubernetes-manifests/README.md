# Kubernetes Manifests

One YAML file per component (matching `GoogleCloudPlatform/microservices-demo` layout) plus `kustomization.yaml` so you can deploy with `kubectl apply -k kubernetes-manifests/` or via the bundled all-in-one file in [release/kubernetes-manifests.yaml](../release/kubernetes-manifests.yaml).

## Files

| File | Resource(s) | 12-Factor Mapping |
|---|---|---|
| `namespace.yaml` | `Namespace` (`eventify`) | Isolation |
| `configmap.yaml` | `ConfigMap` (`eventify-config`) | Factor III (Config) |
| `secret.yaml` | `Secret` (`eventify-secret`) | Factor III (Secrets) |
| `postgres.yaml` | `StatefulSet` + `Service` | Factor IV (Backing Service) |
| `rabbitmq.yaml` | `Deployment` + `Service` | Factor IV (Backing Service) |
| `mailpit.yaml` | `Deployment` + `Service` | Factor IV (Backing Service) |
| `db-bootstrap-job.yaml` | `Job` (`migrate` + `seed-admin`) | Factor XII (Admin Processes) |
| `registrationservice.yaml` | `Deployment` (2 replicas) + `Service` | Factors VI, VII, VIII, IX |
| `notificationservice.yaml` | `Deployment` (2 replicas) + `Service` | Factors VI, VIII, IX |
| `frontend.yaml` | `Deployment` (2 replicas) + `Service` | Factors V, VII, X |
| `loadgenerator.yaml` | `Job` (15-request burst) | Factor VIII testing |
| `kustomization.yaml` | Kustomize resource index | Ordered apply (`kubectl apply -k`) |

## Step-by-Step Deployment

### 1. Build images (and load into local cluster if not using a registry)

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env.example --profile loadtest build
```

Load local images into your cluster if running locally:
- **Kind:**
  ```bash
  kind load docker-image eventify/frontend:local eventify/registrationservice:local eventify/notificationservice:local eventify/loadgenerator:local
  ```
- **Minikube:**
  ```bash
  minikube image load eventify/frontend:local eventify/registrationservice:local eventify/notificationservice:local eventify/loadgenerator:local
  ```
- **k3s:**
  ```bash
  docker save eventify/frontend:local eventify/registrationservice:local eventify/notificationservice:local eventify/loadgenerator:local | sudo k3s ctr images import -
  ```

### 2. Deploy to Kubernetes

Using Kustomize (recommended, preserves resource order):
```bash
kubectl apply -k kubernetes-manifests/
```

Or using the single all-in-one release manifest:
```bash
kubectl apply -f release/kubernetes-manifests.yaml
```

### 3. Wait for bootstrap Job & Pods

```bash
kubectl -n eventify wait --for=condition=complete job/eventify-db-bootstrap --timeout=120s
kubectl -n eventify get pods,svc
```

### 4. Access the UIs via port-forward

```bash
# User & Admin GUI -> http://localhost:8080 and http://localhost:8080/admin
kubectl -n eventify port-forward svc/frontend 8080:80

# Mailpit Inbox -> http://localhost:8025
kubectl -n eventify port-forward svc/mailpit 8025:8025

# RabbitMQ Management UI -> http://localhost:15672
kubectl -n eventify port-forward svc/rabbitmq 15672:15672
```

### 5. Scaling & Cleanup

```bash
# Scale API and worker independently (Factor VIII)
kubectl -n eventify scale deployment/registrationservice --replicas=3
kubectl -n eventify scale deployment/notificationservice --replicas=3

# Cleanup
kubectl delete -k kubernetes-manifests/
```
