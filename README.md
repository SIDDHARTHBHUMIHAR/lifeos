# LifeOS

Personal life operating system: tasks, goals, habits, finance, knowledge and developer activity in one place.

```
backend/    Go API (Gin, GORM, PostgreSQL, Redis) – modular monolith
frontend/   Next.js + TypeScript + Tailwind (PWA later)
deploy/     Docker Compose (and later Terraform / Kubernetes)
docs/       Plan, decisions, specs
```

## Requirements

Go (any version 1.21+; the `go` command fetches the 1.27.5 toolchain pinned in `backend/go.mod`), Node 24 LTS (`frontend/.nvmrc`; run `nvm use` in `frontend/`), Docker with the Compose v2 plugin (`docker compose`).

## Quick start

```bash
cp .env.example .env
make infra-up      # Postgres :5433, Redis :6379, Mailpit (email) http://localhost:8025
make migrate
make api           # http://localhost:8000/api/v1/health/ready
make worker        # background jobs: syncs, reminders, emails
make web           # http://localhost:3000
```

Or run everything in containers: `make up`.

CI (`.github/workflows/ci.yml`) runs on every push and PR. Images publish to GHCR from `main`.

Run `make help` for all targets. See [docs/PLAN.md](docs/PLAN.md) for decisions and progress.
