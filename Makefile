SHELL := /bin/bash
COMPOSE := docker compose -f deploy/docker-compose.yml
# Load .env (if present) into recipes that run on the host.
ENV := set -a; [ -f .env ] && . ./.env; set +a;

.PHONY: help infra-up infra-down up down logs migrate migrate-status migrate-down migration vapid-keys prod-init prod-up prod-down prod-logs prod-ps prod-backup prod-restore prod-monitoring-up prod-monitoring-down prod-deploy prod-restart api worker web test test-integration lint

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-16s %s\n", $$1, $$2}'

infra-up: ## Start Postgres, Redis and Mailpit (http://localhost:8025)
	$(COMPOSE) up -d postgres redis mailpit

infra-down: ## Stop Postgres, Redis and Mailpit
	$(COMPOSE) stop postgres redis mailpit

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

# Production runs from its own checkout so deploys never touch this working tree (decision 27).
PROD_HOME ?= $(HOME)/lifeos-prod
PROD_DIR := $(PROD_HOME)/deploy/prod
PROD := docker compose --env-file $(PROD_DIR)/.env -f $(PROD_DIR)/compose.yml

prod-init: ## Production: first-time install in $(PROD_HOME) (generates .env, starts the stack)
	$(PROD_DIR)/lifeos install

prod-deploy: ## Production: deploy the newest green main commit now (cron does this every 5 min)
	$(PROD_DIR)/autodeploy.sh

prod-restart: ## Production: apply .env changes to the deployed release (no build, no new images)
	$(PROD) up -d --no-build --remove-orphans
	$(PROD) restart caddy

prod-up: ## Production: build the checked-out commit locally and (re)start (fallback if GHCR is unreachable)
	IMAGE_TAG=local $(PROD) up -d --build --remove-orphans
	$(PROD) restart caddy # pick up Caddyfile edits (its admin API is off, so no hot reload)

prod-down: ## Production: stop the stack (data is kept)
	$(PROD) down

prod-logs: ## Production: tail logs
	$(PROD) logs -f --tail=100

prod-ps: ## Production: show service status
	$(PROD) ps

prod-backup: ## Production: run a backup now (also runs nightly at 02:30)
	$(PROD) exec backup backup.sh

prod-restore: ## Production: restore a dump, e.g. make prod-restore file=$(PROD_DIR)/backups/db/lifeos-2026-12-13.dump
	$(PROD_DIR)/restore.sh $(abspath $(file))

prod-monitoring-up: ## Production: start monitoring + alerting (Prometheus, Alertmanager, node-exporter, Grafana; ~450 MB RAM)
	$(PROD) --profile monitoring up -d --no-build prometheus alertmanager node-exporter grafana

prod-monitoring-down: ## Production: stop monitoring and alerting (history is kept)
	$(PROD) --profile monitoring stop prometheus alertmanager node-exporter grafana

vapid-keys: ## Print a new Web Push (VAPID) key pair for .env
	cd backend && go run ./cmd/vapidkeys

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
