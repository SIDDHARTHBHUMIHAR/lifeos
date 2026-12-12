SHELL := /bin/bash
COMPOSE := docker compose -f deploy/docker-compose.yml
# Load .env (if present) into recipes that run on the host.
ENV := set -a; [ -f .env ] && . ./.env; set +a;

.PHONY: help infra-up infra-down up down logs migrate migrate-status migrate-down migration api worker web test test-integration lint

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-16s %s\n", $$1, $$2}'

infra-up: ## Start Postgres and Redis only
	$(COMPOSE) up -d postgres redis

infra-down: ## Stop Postgres and Redis
	$(COMPOSE) stop postgres redis

up: ## Build and start the full stack in Docker
	$(COMPOSE) up -d --build

down: ## Stop the full stack
	$(COMPOSE) down

logs: ## Tail stack logs
	$(COMPOSE) logs -f

migrate: ## Apply all pending migrations
	$(ENV) cd backend && go run ./cmd/migrate up

migrate-status: ## Show migration status
	$(ENV) cd backend && go run ./cmd/migrate status

migrate-down: ## Roll back the last migration
	$(ENV) cd backend && go run ./cmd/migrate down

migration: ## Create a migration: make migration name=create_users
	cd backend && go run ./cmd/migrate create $(name)

api: ## Run the API on the host
	$(ENV) cd backend && go run ./cmd/api

worker: ## Run the background worker on the host
	$(ENV) cd backend && go run ./cmd/worker

web: ## Run the Next.js dev server
	cd frontend && npm run dev

test: ## Run backend and frontend checks
	cd backend && go test ./...
	cd frontend && npm run lint

test-integration: ## Backend tests against real Postgres/Redis (wipes the test DB)
	$(ENV) cd backend && go test -count=1 ./...

lint: ## Vet the backend
	cd backend && go vet ./...
