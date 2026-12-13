# LifeOS – Working Plan

Source of truth for scope: SOP **LIFEOS-ENG-001 v2.0**. This file tracks decisions and the current phase.

## Decisions (ADR log)

| # | Date | Decision | Why |
|---|------|----------|-----|
| 1 | 2026-12-12 | Single monorepo: `backend/`, `frontend/`, `deploy/`, `docs/` | One developer; atomic changes across API + UI; one CI pipeline. |
| 2 | 2026-12-12 | Server-side sessions (opaque token in `HttpOnly` cookie, session row in Postgres, cached in Redis) instead of JWT | Instant revocation, "log out all devices", matches the SOP's `sessions` table. |
| 3 | 2026-12-12 | Email + password login first. "Sign in with GitHub" arrives with the GitHub integration in Phase 2 | Keeps Phase 1 small. The GitHub OAuth app is needed in Phase 2 anyway. |
| 4 | 2026-12-12 | SQL migrations with goose (embedded). GORM is used for queries only, never `AutoMigrate` | Reviewable, reversible schema changes. |
| 5 | 2026-12-12 | Go **1.27.5** pinned in `go.mod`. The `go` command downloads that toolchain automatically (`GOTOOLCHAIN=auto`), so the system Go does not matter. CI and the Dockerfile follow `go.mod` | Upgraded from the system Go 1.22 (out of support). govulncheck now blocks CI. |
| 6 | 2026-12-12 | Local ports: API 8000, Postgres 5433, Redis 6379, web 3000 | 8080 (Jenkins) and 5432 (host Postgres) are already in use. |
| 7 | 2026-12-12 | CSRF defence = SameSite=Lax cookie + server-side Origin allowlist on writes (no CSRF token) | Web and API are same-site; avoids token plumbing. Revisit if they ever become cross-site. |
| 8 | 2026-12-12 | Register returns 409 for an existing email | Unavoidable without email verification. Login responses never reveal whether an account exists. |
| 9 | 2026-12-12 | GitHub via a **GitHub App** (user-to-server tokens, read-only permissions, expiring + refresh tokens), not an OAuth App | Least privilege. An OAuth App needs the `repo` scope (full write) to read private repos. |
| 10 | 2026-12-12 | LeetCode via its public GraphQL endpoint by username (no credentials), with manual entry as fallback | No official API. Public profile data only, so nothing sensitive is stored. Manual entry keeps the feature alive if the endpoint changes. |
| 11 | 2026-12-12 | "Sign in with GitHub" never auto-links to an existing account by email | LifeOS does not verify emails, so auto-linking would allow pre-account takeover. Users link GitHub from settings while logged in. |
| 12 | 2026-12-12 | Background jobs use asynq (Redis): retries with backoff, archive as dead-letter queue, cron scheduler | Covers SOP §10 without writing a queue. |
| 13 | 2026-12-12 | `sync_history` records every sync attempt. No `sync_jobs` table: the scheduler derives due work from `integrations.last_sync_started_at` | One source of truth for "when did this last sync". |
| 14 | 2026-12-12 | Integration tokens are sealed with AES-256-GCM in the app (key ring in `ENCRYPTION_KEYS`, integration ID as AAD) | DB dumps and backups never contain usable tokens. Rotation means prepending a key. |
| 15 | 2026-12-12 | `developer_daily_stats` is a SQL **view** over synced GitHub/LeetCode data and manual entries, not a table | It can never drift from its sources and needs no recompute hooks. It can become a materialized view if it ever gets slow. |
| 16 | 2026-12-12 | Frontend on Next 16 / React 19.3 / ESLint 10 / TypeScript 6.0 / Node 24 LTS (`frontend/.nvmrc`). TypeScript 7 deferred | `eslint-config-next` 16 caps TypeScript below 6.1. Node 20 reached end of life in April 2026. |
| 17 | 2026-12-12 | Task boards use fixed columns (todo / in_progress / blocked / done). Recurring tasks follow a fixed schedule: completing one spawns the next occurrence in the same series | Status keeps one meaning for analytics and the AI assistant. Fixed schedules don't drift when a task is done late. |
| 18 | 2026-12-12 | Calendar is LifeOS-only in Phase 3; Google Calendar sync later as an integration | Avoids a Google Cloud OAuth setup now; the Phase 2 integration framework fits it later. |
| 19 | 2026-12-12 | Notifications: in-app + email via SMTP (Mailpit locally); push in Phase 6 | Works with any mail provider; no credentials needed in development. |
| 20 | 2026-12-12 | **Zero running cost** is a project constraint: prefer free, self-hostable components and flag anything paid | The owner's requirement. Shapes choices for storage, AI (Phase 5) and hosting (Phase 7). |
| 21 | 2026-12-12 | One currency per user (profile, default INR); amounts are int64 minor units | Exact arithmetic with no float rounding. Multi-currency can be added later without breaking data. |
| 22 | 2026-12-12 | Uploaded files go on local disk behind a storage interface (no MinIO/S3 for now) | Zero cost (decision 20). MinIO no longer publishes free community images. S3/R2 can be added later behind the same interface. |
| 23 | 2026-12-12 | AI through one provider-neutral OpenAI-compatible chat-completions client; Groq free tier by default | Zero cost (decision 20). Groq, Gemini, OpenRouter and Ollama all speak this format, so switching provider is a change to `AI_BASE_URL`/`AI_MODEL`. Plain HTTP, no SDK. |
| 24 | 2026-12-12 | The assistant reads only the modules the user allows (all by default) and every change waits for explicit approval | Data leaves the server only for a question that needs it. A misbehaving model can't change anything by itself; every tool call is recorded and approved changes go to `audit_logs`. |
| 25 | 2026-12-13 | PWA with a hand-written service worker (no next-pwa/Workbox) | A few dozen lines we fully understand; Next's experimental `useOffline` only covers server-rendered data, and LifeOS pages fetch from the API in the browser. |
| 26 | 2026-12-13 | Production runs on this PC as a separate Compose project behind Caddy, served over HTTPS by Tailscale (`tailscale serve`); Terraform deferred | Zero cost, private to the owner's devices, real certificates without a domain. One origin (`/api` proxied) removes cross-site cookies/CORS. Terraform becomes useful only if LifeOS moves to a cloud VM. |
| 27 | 2026-12-13 | Continuous deployment is pull-based: cron on this PC runs `autodeploy.sh` every 5 minutes, deploying the newest main commit whose CI-built images exist (images publish only when every check passed), from a separate checkout (`~/lifeos-prod`), with a health check and automatic rollback | Free, no inbound access or self-hosted runner, deploys exactly the tested artifacts, builds nothing on this small machine. Least-privilege credentials: a read-only fine-grained token for this repo and a read:packages registry login. Migrations are forward-only, so they must stay backward compatible for one release (rollback only swaps app containers). |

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
- [x] Push to GitHub and confirm the first CI run is green
- [x] Upgrade Go toolchain to 1.27.5 and make govulncheck blocking

## Phase 2 – Developer Command Center

- [x] **2a. Integration foundation**: encrypted credentials, `integrations` / `sync_history` / `oauth_accounts`, provider interface, worker binary (asynq) with retries, backoff, rate-limit-aware delays and dead-letter archive, 5-minute scheduler, per-integration dedup. API: list, get, history, sync now, disconnect
- [x] **2b. GitHub App**: connect flow + Sign in with GitHub (PKCE, browser-bound state), token refresh with rotation, sync of repos / languages / commits / PRs / issues / Actions runs / contribution calendar, rate-limit handling, revoke on disconnect. UI: GitHub button, Settings → Integrations, Developer page. Setup guide: `docs/github-app.md`
- [x] **2c. LeetCode**: connect by username (validated), public GraphQL sync of profile / solved by difficulty / acceptance / calendar / recent accepted (difficulty looked up once per problem) / contests; manual entries that survive disconnect; streaks; UI on Developer + Integrations pages. Verified live against leetcode.com on 2026-12-12
- [x] **2d. Developer analytics**: `developer_daily_stats` view, `GET /analytics/developer` (daily series, 12 weekly buckets, streaks, weekly consistency, this-vs-last week), activity heatmap + weekly bars (validated palette, hover tooltips, table views, dark mode), live dashboard widgets
- [x] Personal coding goals: delivered as "coding" goals in Phase 3b

## Phase 3 – Productivity Modules

- [x] **3.0 Frontend platform upgrade**: Next 16, ESLint 10 (native flat config), TypeScript 6.0, Node 24 LTS in Docker/CI; PostCSS override dropped (Next 16 ships a patched one)
- [x] **3a. Tasks & projects**: tasks (priority, tags, category, due date/time in user timezone, recurrence with fixed schedule + series history), projects (colors, archive, delete moves tasks to Inbox), categories, filters/search/paging, stats + 30-day completion history. UI: list grouped by due date, drag-and-drop board, editor, projects page, dashboard widget
- [x] **3b. Goals & habits**: goals as milestones / numeric target / coding target (commits, problems solved, active days or contributions per week, month or date range, measured from `developer_daily_stats`); habits daily / on weekdays / N× per week with per-day logs in user timezone, streaks (days or weeks), 30-day completion, weekly target progress; Goals + Habits pages, dashboard widgets
- [x] **3c. Calendar**: events (timed / all-day multi-day, location, color, reminders stored for 3d), repeat rules shared with tasks (`platform/recurrence`) expanded per window in the event's timezone so local time holds across DST; `/calendar?from&to` combines event occurrences with tasks due; month grid + day panel + event editor, times shown in the profile timezone. Editing a repeating event edits the series (per-occurrence exceptions later)
- [x] **3d. Notifications & reminders**: in-app inbox (bell, unread count, read/read-all), per-kind in-app/email preferences, SMTP email via worker jobs with retries (Mailpit locally), event reminders and task-due reminders scanned every minute (idempotent via dedupe keys, 10-minute late tolerance), morning digest at the user's local hour, CI-failure and reconnect alerts from integrations, test notification. Verified live: worker → notification → email in Mailpit

## Phase 4 – Personal Management

- [x] **4a. Finance core**: currency in profile, income/expense categories (defaults seeded on first use), transactions (filters, search, tags), monthly budgets per category + overall with 80%/100% alerts, savings goals with contributions, monthly summary (totals, savings rate, by category, top payees, daily series, 12 months). UI: Finance page with validated two-series chart, budgets, savings goals; Profile settings (name, timezone, currency); dashboard expenses widget
- [x] **4b. Subscriptions & recurring expenses**: weekly/monthly/quarterly/yearly plans anchored to their start date (no month-end drift), hourly worker job logs each payment as an expense (unique per plan+date, catches up missed periods), renewal reminders N days before, pause/cancel/resume (resume reschedules, never back-charges), monthly/yearly totals; Subscriptions page
- [x] **4c. CSV import**: any bank's CSV (delimiter + BOM handling, header-based column guess, 11 date formats, signed or debit/credit amounts, exact decimal parsing incl. Indian grouping / Dr-Cr / parentheses), dry-run review with per-line errors, fingerprint dedupe (re-import adds nothing; identical same-day rows kept), categories learned from history, import batches with undo; 2 MB / 5,000 rows limits
- [x] **4d. Knowledge hub**: Markdown notes (pin, tags, title from first line, safe rendering via react-markdown, no raw HTML), bookmarks (http(s) only, read/unread, no server-side fetch to avoid SSRF), learning resources (book/course/article/video/podcast, want → in progress → done with auto dates from progress, ratings), unified full-text search (generated tsvectors, prefix tsquery from sanitized tokens, ranked, highlighted snippets HTML-escaped server-side)
- [x] **4e. Documents**: local-disk storage behind a `storage.Store` interface (server-generated keys, atomic writes, 0600 files), streamed multipart uploads, type sniffed from bytes (PDF / PNG / JPEG / WebP / text; markup refused), 20 MB per file + per-user quota, downloads with sandbox CSP + nosniff + range support (verified inline in Chrome's PDF viewer), attach to notes, included in search; Docker volume `uploads`
- [x] Account deletion also removes stored files (hardening H1)

## Phase 5 – AI Assistant

- [x] **5a. Assistant core**: OpenAI-compatible client (retry on 5xx, 429 → Retry-After, provider errors never echo the request), 16 tools over existing services (10 reads; create task/event, complete task, add transaction, save note, log habit wait for approval), per-module permissions offered *and* enforced at call time, tool-calling loop (6 rounds, results truncated, history trimmed to whole turns), saved conversations, approval with an atomic claim (no double runs) + audit log, per-user minute/day limits, Assistant page and Settings → AI with activity log
- [x] **5b. Reports & quick actions**: weekly report written Sunday 18:00 local (hourly job, catches up if the worker was down, skips weeks before sign-up), deterministic numbers from SQL for allowed modules only + one AI summary (numbers-only fallback when the AI is unavailable), saved as a `weekly-report` note (regenerating rewrites the same note), notification + email (new `weekly_report` kind), on-demand "this week so far" (counts toward the AI quota), per-user toggle; "Plan my day" / "Analyze my spending" on the Assistant page and dashboard (`/assistant?ask=`); `reasoning_effort=low` for gpt-oss (default effort used the whole token budget thinking and returned nothing)

## Phase 6 – PWA

- [x] **6a. Installable & mobile**: manifest (standalone, shortcuts incl. Plan my day), icons (any + maskable + Apple touch), theme colours per scheme, safe-area insets; phone bottom tab bar (Home, Tasks, Calendar, Assistant, More sheet) and active links on desktop; service worker (hashed build files cache-first, offline page for page loads, never touches the API); security headers. Verified: Chrome reports no installability errors, offline page shown with the web server stopped
- [x] **6b. Offline reading**: service worker saves API reads (network-first; never auth, health or document content; a 401 wipes them) and visited/prefetched page shells; offline banner with the saved-at time; writes offline fail with a clear message; saved data wiped on sign-in and sign-out; a network error no longer counts as signed out; sign-out while offline is refused (the session would survive). Verified with the API and web containers stopped. Found on the way: the `/sw.js` CSP from the Next PWA guide (`default-src 'self'`) blocks the worker's own API fetches, so it now allows the API origin
- [x] **6c. Push notifications**: VAPID Web Push (free: browsers' own push services; keys via `make vapid-keys`) as a third channel per notification kind with defaults; subscriptions only accepted for known push services (FCM, Mozilla, Apple, Windows) because the server POSTs to the endpoint; worker job sends to every device, drops 404/410 subscriptions, no retries (late reminders are worse than none); service worker shows the notification and opens/focuses the linked page; Settings → Notifications "Push on this device" (iPhone/iPad: Home Screen app required); sign-out removes the device's subscription. Verified: integration test decrypts the RFC 8291 payload on a fake device; live run delivered through FCM to Chrome

## Phase 7 – Production Engineering

- [x] **7a. Production stack**: `deploy/prod` Compose project (`lifeos-prod`, own volumes/DB), Caddy single origin on 127.0.0.1:8088 (`/api` → API, rest → web), generated secrets (`make prod-init`, never overwrites), Redis password, memory limits, log rotation, restart policies; API refuses production with the dev encryption key, insecure cookies or non-HTTPS origins; `TRUSTED_PROXIES` so rate limits see real client IPs (verified through the proxy chain); web built with a relative API URL
- [x] **7b. Backups**: `backup` service (cron 02:30 local) writes a verified `pg_dump` (7 daily + 4 Sunday dumps kept) and copies new uploads (never deletes) to `deploy/prod/backups`, owned by the host user; healthcheck goes unhealthy after 26 h without success; `make prod-backup`, `make prod-restore file=…` (stops API/worker, restores in one transaction, copies missing uploads back). Drilled: data changed after a backup was rolled back, deleted upload files came back. Found on the way: BusyBox `cp -an src/. dst/` copies nothing and `cp -n` skips existing directories, so uploads are copied per file and every backup verifies all files are present. Offsite copy of `deploy/prod/backups` and `deploy/prod/.env` is the owner's choice (e.g. a USB drive or free cloud storage)
- [x] **7c. Monitoring**: Prometheus metrics (requests by route template/status, latency histograms, background jobs by type/result, Go runtime) on an internal-only listener (`METRICS_ADDR=:9090`, never routed by Caddy); optional `monitoring` profile with Prometheus (15 d / 1 GB retention) and Grafana at `PUBLIC_URL/grafana/` (generated admin password, no sign-up/anonymous access) with a provisioned "LifeOS overview" dashboard; off by default to save RAM (`make prod-monitoring-up/down`); `make prod-up` restarts Caddy so Caddyfile edits apply
- [x] **7d. Operations**: `docs/operations.md` runbook (setup, updates, backups incl. offsite copy, restore to a new machine, monitoring, secret rotation, troubleshooting); CI job validates the deploy scripts (shellcheck), the production Compose file and the Caddyfile
- [x] Go live (2026-12-13): https://siddharth.taila76647.ts.net (tailnet only, Let's Encrypt certificate via Tailscale). Verified over real HTTPS: Secure/HttpOnly/Lax session cookie, no installability errors, service worker active, push delivered through FCM, real Tailscale client IPs. Fixed on the way: new accounts now take the browser's timezone (they started in UTC, so "today" was wrong in India)

## Release readiness (SOP §20)

- [x] **CD**: pull-based deploys (decision 27): CI publishes production images only after all checks; `deploy/prod/autodeploy.sh` + cron every 5 min; production moved to `~/lifeos-prod`. Verified: first deploy in 29 s from CI images, idempotent re-run, rollback drill (simulated failed health check → previous release restored, failed commit not retried), old images pruned (current + previous kept), and this commit deployed itself via cron
- [x] Owner: production GitHub App (installed; permissions fixed after the first sync hit a 403, which also led to per-resource permission handling), LeetCode `sidd_rai`, push on the phone. Commits in this repo are now authored as SIDDHARTHBHUMIHAR (the old email belongs to sp3640, so earlier commits count for that account)
- **All SOP §20 acceptance criteria met (2026-12-13).**

## Phase 8 – Platform Expansion (owner's priorities: advanced analytics, self-hosting package)

- [x] **8a. Insights** (`/insights`, `GET /api/v1/insights?days=30..365`): daily series of tasks completed, habit completion (scheduled habits only), coding activity, spending and notes in the user's timezone; weekday profiles ("best day"); correlations between areas (Pearson over shared days, shown only with ≥14 active days, ≥5 non-zero days per series and |r| ≥ 0.3) with a plain-language "on days you code, you complete more tasks: 2.7 vs 0.5" comparison; 12-month timeline; goal forecasts (progress vs a steady pace to the deadline, projected finish, needed pace per week). Pure SQL/Go, no AI. Verified with a seeded year of patterned data (dev DB account `insights-demo@example.com`): the planted patterns were found
- [x] **8b. Self-hosting package**: `lifeos` CLI (install with domain/Let's Encrypt, Tailscale or localhost; update with backup + automatic rollback that prints the API's error; status/start/stop/logs/backup/restore), version stamped into builds (`/health/live`), API image ships `vapidkeys` (no Go on the host), parameterized compose (+ `compose.public.yml` for 80/443), production allows `http://localhost`, tags `v*` publish versioned images and a GitHub Release bundle; `docs/self-hosting.md`. Verified with a fresh install from a source-free bundle (40 s to healthy, sign-up/tasks/Insights/service worker over `http://localhost`, backup, no-op update, refused install over an existing installation's data, and a real failed update to an older incompatible release rolled back with the cause shown)
- [x] First release `v1.0.0` (2026-12-13); images kept private by the owner's choice

## Hardening (SOP gaps, owner's order: 1–4 and 9 first)

- [x] **H1. Data export and account deletion** (§13): `GET /users/me/export` streams a ZIP of every user-owned table (found from the schema, so new modules are included automatically) as JSON plus uploaded documents, leaving out the password hash, session/push secrets and encrypted tokens; `DELETE /users/me` confirms with the password (or the email for GitHub-only accounts), revokes connected services, purges sessions including Redis-cached ones, deletes stored files, then the user row (every table cascades). Settings → Profile → Your data
- [x] **H2. Encrypted backups, RPO/RTO, scheduled restore tests** (§13, §17): `lifeos-backup` image (Postgres tools + age, built by CI); dumps and uploads encrypted to an age public key (the private key, needed only to restore, lives in `.env`); weekly restore test into a throwaway database; healthcheck fails on a stale backup or a failed restore test; restore decrypts in the container and streams into pg_restore; plain backups from before are deleted; RPO 24 h / RTO 30 min documented. Drilled in an isolated stack: no plaintext in backups, restore test OK, deleted task and file restored, a corrupted backup made the test fail and the service unhealthy
- [x] **H3. Alerting and error tracking** (§5, §16): 15 Prometheus alert rules (API/worker/dependency down, error rate, latency, failing jobs, dead letters, backlog, broken integrations, failing outside services and notifications, stale backup, failed restore test, disk <10%, memory) → Alertmanager → API internal webhook (token) → "System alerts" notification to the owner(s) (push/email/in-app, deduplicated); error tracking groups server errors, panics, failed jobs and browser errors (ids/emails scrubbed) in `error_events`, shown on the owner-only Settings → System page
- [x] **H4. Metrics** (§16): DB pool stats, Postgres/Redis up, queue depth by state (incl. dead letters), integrations by status, sync runs, outside-service calls by result (GitHub, LeetCode, AI, push), email/push delivery, build version, host disk/memory (node-exporter), backup age and restore-test result (textfile metrics written by the backup scripts)
- [x] **H5. Security testing in CI** (§13): gosec over all Go code (14 findings triaged: real ones fixed, by-design ones justified in code); Trivy on every image before publishing (fixed: backup image moved off postgres:16-alpine whose gosu had 26 Go CVEs; npm removed from the web runtime, 22 tar CVEs; apk upgrade in both, now 0 critical/high); OWASP ZAP baseline against the full stack started from the commit's images; images publish only after all of these plus govulncheck and npm audit pass

## Remaining SOP features

- [x] **Dashboard customisation** (§6.1): show/hide and reorder widgets (Customize; keyboard- and phone-friendly ↑/↓), saved on the profile (`dashboard` JSON, ids validated by shape so new widgets need no backend change), new widgets appended automatically; new widgets from the SOP list: Today (events + tasks due), Upcoming events (7 days), Notifications (unread)
- [x] **GitHub advanced analytics** (§6.2): release tracking (synced per repository, permission-tolerant), repository health 0–100 / A–F from five self-explaining signals (recent push, CI success rate of the last 20 runs, PRs open over 2 weeks, open issue backlog, recent releases), project activity reports (weekly commits, PRs opened/merged, issues opened/closed, releases; 4–52 weeks) with releases, multi-repository overview on the Developer page (weakest first). Found on the way: GORM maps `StalePRs` to `stale_p_rs`, so raw-scan structs now name their columns
- [ ] Offline edits and conflict resolution (§7.3)
- [ ] Semantic search and AI document summaries (§6.6)
- [ ] Staging environment and production approval (§14.2, §15)
