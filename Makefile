SHELL := /bin/bash
COMPOSE := docker compose
API := $(COMPOSE) exec -T api

.PHONY: help up down logs test lint seed fmt clean

help:  ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
	  awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-8s\033[0m %s\n", $$1, $$2}'

up:  ## Build and start api, ml, mailpit in the background
	$(COMPOSE) up -d --build
	@echo
	@echo "api    → http://localhost:8080/health"
	@echo "ml     → http://localhost:8000/health"
	@echo "mailpit→ http://localhost:8025"

down:  ## Stop the stack (keeps the SQLite volume)
	$(COMPOSE) down

logs:  ## Tail logs from all services
	$(COMPOSE) logs -f --tail=100

test:  ## Run Go tests; Python + web once those scaffolds exist
	cd api-go && go test ./...
	@if [ -d ml-py/tests ]; then cd ml-py && python -m pytest -q; fi
	@if [ -f web/package.json ]; then cd web && npm test -- --run; fi

lint:  ## go vet + ruff + next lint (if present)
	cd api-go && go vet ./...
	@if command -v ruff >/dev/null 2>&1; then (cd ml-py && ruff check app); else echo "ruff not installed, skipping"; fi
	@if [ -f web/package.json ]; then cd web && npm run lint; fi

seed:  ## Load data/*.csv into SQLite (falls back to a no-op message)
	@if [ ! -d data ] || [ -z "$$(ls -A data/*.csv 2>/dev/null)" ]; then \
	  echo "no seed CSVs in data/ yet — see data/README.md"; \
	else \
	  cd api-go && go run ./cmd/seed; \
	fi

fmt:  ## go fmt + ruff format
	cd api-go && go fmt ./...
	@if command -v ruff >/dev/null 2>&1; then (cd ml-py && ruff format app); fi

clean:  ## Remove containers, volumes and local build artefacts
	$(COMPOSE) down -v || true
	rm -rf api-go/data/*.db* api-go/coverage.out
	rm -rf web/node_modules web/.next ml-py/.venv