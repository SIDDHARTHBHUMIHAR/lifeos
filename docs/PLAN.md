# LifeOS – Working Plan

Source of truth for scope: SOP **LIFEOS-ENG-001 v2.0**. This file tracks decisions and the current phase.

## Decisions (ADR log)

| # | Date | Decision | Why |
|---|------|----------|-----|
| 1 | 2026-12-12 | Single monorepo: `backend/`, `frontend/`, `deploy/`, `docs/` | One developer; atomic changes across API + UI; one CI pipeline. |
| 2 | 2026-12-12 | Server-side sessions (opaque token in `HttpOnly` cookie, session row in Postgres, cached in Redis) instead of JWT | Instant revocation, "log out all devices", matches the SOP's `sessions` table. |
| 3 | 2026-12-12 | Email + password login first. "Sign in with GitHub" arrives with the GitHub integration in Phase 2 | Keeps Phase 1 small. The GitHub OAuth app is needed in Phase 2 anyway. |
| 4 | 2026-12-12 | SQL migrations with goose (embedded). GORM is used for queries only, never `AutoMigrate` | Reviewable, reversible schema changes. |
| 5 | 2026-12-12 | Go 1.22 (the installed toolchain). Dependencies pinned to versions that support it | Upgrade to a current Go release later as its own change. |
| 6 | 2026-12-12 | Local ports: API 8000, Postgres 5433, Redis 6379, web 3000 | 8080 (Jenkins) and 5432 (host Postgres) are already in use. |
| 7 | 2026-12-12 | CSRF defence = SameSite=Lax cookie + server-side Origin allowlist on writes (no CSRF token) | Web and API are same-site; avoids token plumbing. Revisit if they ever become cross-site. |
| 8 | 2026-12-12 | Register returns 409 for an existing email | Unavoidable without email verification. Login responses never reveal whether an account exists. |

## Conventions

- API prefix `/api/v1`. Success: `{"data": ..., "meta": {...}}`. Error: `{"error": {"code", "message", "details"}, "request_id"}`.
- Every request carries `X-Request-ID`. Logs are structured (slog) and never contain bodies, tokens or PII.
- Backend modules live in `backend/internal/modules/<name>/` with `handler.go`, `service.go`, `repository.go`, `model.go` and tests.
- Every user-owned table has `user_id` and every repository query is scoped by it.
- Timestamps are `timestamptz` in UTC. IDs are UUIDs.

## Phase 1 – Platform Foundation

- [x] Monorepo, Makefile, `.env.example`
- [x] Go API skeleton: config, structured logging, request IDs, recovery, CORS, standard responses
- [x] Health endpoints `/api/v1/health/live` and `/health/ready`
- [x] Migrations tooling (goose) + base migration
- [x] Docker Compose: Postgres, Redis, migrate, api
- [x] Next.js frontend scaffold
- [x] Auth: register, login, logout, sessions (hashed tokens, Redis-cached), argon2id, rate limiting, Origin-based CSRF check
- [x] Users: `GET/PATCH /users/me` (display name, timezone, avatar, bio)
- [x] Frontend: login/register pages, authenticated layout, initial dashboard shell
- [x] Frontend container in Compose (Next.js standalone image)
- [x] CI: GitHub Actions (gofmt, tidy, vet, race tests with Postgres/Redis, govulncheck, lint, typecheck, build, npm audit, images to GHCR tagged `sha-<commit>`)
- [x] Dependabot for Go, npm, Actions and Docker base images
- [ ] Push to GitHub and confirm the first CI run is green
- [ ] Upgrade Go toolchain (then make govulncheck blocking)
