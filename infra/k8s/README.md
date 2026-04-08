# Kubernetes

Place **Helm charts** or **raw manifests** here (e.g. `base/`, `overlays/` for Kustomize).

**Conventions:**

- One **Deployment** per service in `services/*` (`api`, `realtime`, `workers`).
- **ConfigMaps / Secrets** reference the same env var names as `.env.example` files (with `API_`,
  `REALTIME_`, `WORKERS_` prefixes).

No manifests are committed in this skeleton — add them when the deployment shape is defined.
