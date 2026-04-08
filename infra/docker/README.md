# Docker images

| File                | Role                                                                                 |
| ------------------- | ------------------------------------------------------------------------------------ |
| `Dockerfile.node`   | Multi-stage **Vite build** + **nginx** static serving.                               |
| `Dockerfile.python` | **API** or **workers** via `SERVICE_PATH` and `PYTHON_MODULE` build-args.            |
| `Dockerfile.go`     | **Realtime** binary; **build context** must be `services/realtime` (see `Makefile`). |

**Go:** Run `go mod tidy` in `services/realtime` locally (generates `go.sum`) before locking
production image digests.

**Python:** `PYTHON_MODULE` is the package name passed to `python -m` (`vt_api` or `vt_workers`).
