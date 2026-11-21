# Kubernetes Manifests

Plain Kubernetes manifests to run the exact same Eventify container images (Factor V & X) on any local or cloud Kubernetes cluster (Kind, Minikube, k3s, GKE, EKS).

## How the 12 Factors Map to Kubernetes Here

| Factor | Kubernetes Resource |
|---|---|
| **III. Config** | `01-configmap.yaml` (non-secret) + `02-secret.yaml` (sensitive values) injected via `envFrom`. |
| **IV. Backing Services** | `10-postgres.yaml`, `11-rabbitmq.yaml`, `12-mailpit.yaml` attached via cluster DNS (`*.eventify.svc.cluster.local`). |
| **VI & VIII. Stateless Scaling** | `registrationservice` (2 replicas) and `notificationservice` (2 replicas) scale independently with `kubectl scale`. |
| **IX. Disposability** | `readinessProbe`, `livenessProbe`, and `terminationGracePeriodSeconds` allow zero-downtime rolling updates and in-flight worker draining. |
| **XII. Admin Processes** | `20-db-bootstrap-job.yaml` runs `migrate` (initContainer) and `seed-admin` as a one-off Kubernetes `Job` using the exact same release image. |

## Step-by-Step Deployment

### 1. Build images (and load into local cluster if not using a registry)

```bash
docker compose -f docker/docker-compose.yml --env-file docker/.env.example --profile loadtest build
```

If using a local cluster, load the local images into the cluster nodes:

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
- **Remote cluster (GKE/EKS/AKS):** Push the images to your registry and update the `image:` fields in `20-db-bootstrap-job.yaml`, `30-registrationservice.yaml`, `31-notificationservice.yaml`, and `32-frontend.yaml`.

### 2. Apply all manifests

```bash
kubectl apply -f kubernetes-manifests/
```

### 3. Wait for bootstrap Job & Pods to become Ready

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

### 5. Optional: Scaling & Load Test Experiments

```bash
# Scale API and worker independently (Factor VIII)
kubectl -n eventify scale deployment/registrationservice --replicas=3
kubectl -n eventify scale deployment/notificationservice --replicas=3

# Run a 15-request load burst Job
kubectl apply -f kubernetes-manifests/optional/loadgenerator.yaml
kubectl -n eventify logs -f job/eventify-loadgenerator

# Stream structured JSON logs from all worker pods (Factor XI)
kubectl -n eventify logs -l app=notificationservice -f
```

### 6. Cleanup

```bash
kubectl delete -f kubernetes-manifests/
```
