.PHONY: help install dev lint format boundaries clean verify docker-build-api docker-build-web docker-build-realtime

help:
	@echo "VT-Meeting monorepo"
	@echo ""
	@echo "  make install     - install root (npm) + web deps; print Python/Go hints"
	@echo "  make dev         - run local dev (see scripts/dev.sh)"
	@echo "  make lint        - lint web + run boundary checks"
	@echo "  make verify      - generate + validate contracts, lint, tests (local CI parity)"
	@echo "  make format      - format with Prettier (JSON/MD/YAML/TS)"
	@echo "  make boundaries  - fail if apps/services cross-import rules break"
	@echo "  make clean       - remove common build artifacts"

install:
	npm install
	@echo "Python (dev hooks): python3 -m pip install -r requirements-dev.txt && pre-commit install --hook-type pre-commit --hook-type pre-push --hook-type commit-msg"
	@echo "Python (api):    cd services/api && pip install -e '.[dev]'"
	@echo "Python (workers): cd services/workers && pip install -e '.[dev]'"
	@echo "Go (realtime):   cd services/realtime && go mod download"

dev:
	@./scripts/dev.sh

lint:
	npm run lint
	@./scripts/check-boundaries.sh

verify:
	npm run verify

format:
	npm run format

boundaries:
	@./scripts/check-boundaries.sh

clean:
	rm -rf apps/web/dist apps/web/node_modules/.cache
	find . -type d -name __pycache__ -exec rm -rf {} + 2>/dev/null || true

docker-build-web:
	docker build -f infra/docker/Dockerfile.node -t vt-meeting-web:local .

docker-build-api:
	docker build -f infra/docker/Dockerfile.python --build-arg SERVICE_PATH=services/api --build-arg PYTHON_MODULE=vt_api -t vt-meeting-api:local .

docker-build-workers:
	docker build -f infra/docker/Dockerfile.python --build-arg SERVICE_PATH=services/workers --build-arg PYTHON_MODULE=vt_workers -t vt-meeting-workers:local .

docker-build-realtime:
	docker build -f infra/docker/Dockerfile.go -t vt-meeting-realtime:local .
