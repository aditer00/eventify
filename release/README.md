# Release Manifests

Contains the single all-in-one rendered Kubernetes manifest (`kubernetes-manifests.yaml`), generated from `kubernetes-manifests/` via `kubectl kustomize kubernetes-manifests/ > release/kubernetes-manifests.yaml`.

Deploy the entire Eventify stack in one command:

```bash
kubectl apply -f release/kubernetes-manifests.yaml
```
