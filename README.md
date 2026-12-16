# LifeOS

**My personal operating system:** tasks, calendar, habits, fitness, finance, knowledge and an AI assistant in one app. It's self-hosted on my own PC, reachable only from my devices over Tailscale, and costs nothing to run.

**[See the showcase and the demo video →](https://siddharthbhumihar.github.io/lifeos/)**

![The Command Center dashboard](site/media/dashboard.jpg)

## What's inside

| Zone | What it does |
|---|---|
| **Command Center** | A briefing written from the day's data, four vital signs and a map of every zone with live numbers |
| **Active Operations** (tasks) | List and drag-and-drop board, priorities, recurring tasks, quick add |
| **Timeline Center** (calendar) | Month and three-week timeline views, recurring events, reminders, a live countdown |
| **Mission Control** (projects) | Status lights, progress rings and a timeline of each project's tasks |
| **Objectives** (goals) | Milestone and metric goals with forecasts |
| **Daily Challenges** (habits) | Streaks, badges, and habits that tick themselves off from Apple Health |
| **Training Zone** (fitness) | Apple Health numbers sent by an iPhone Shortcut, activity rings, a training week |
| **Treasury** (finance) | Spending breakdown, budgets, subscriptions, savings goals, bank CSV import |
| **Knowledge Vault** | Notes, bookmarks, documents and learning, with search by meaning and a topic graph |
| **Intelligence Center** (insights) | Patterns and correlations across all of the above |
| **The Forge** (developer) | GitHub and LeetCode activity, repository health |
| **Character Progression** | XP, levels, skills and achievements earned from real activity |
| **The Oracle** (assistant) | An AI assistant that can read and act on the data (with approval for changes) |
| **Dead Drop** | Send files and text between my own devices |
| **Arcade** | Ridgeline, an original hill-driving game |

And: an installable app with push notifications, offline changes that sync later, a pull-cord **Game Mode**, a **Zone Wheel** (`z`) and command palette (`Ctrl/⌘ K`), and a few hidden discoveries.

| | |
|---|---|
| ![Game Mode](site/media/gamemode.jpg) | ![Zone Wheel](site/media/wheel.jpg) |
| ![Mission Control](site/media/projects.jpg) | ![Knowledge map](site/media/knowledge.jpg) |

## How it's built

```
backend/    Go API and worker (Gin, GORM, PostgreSQL, Redis): a modular monolith
frontend/   Next.js + React + TypeScript + Tailwind, installable PWA
deploy/     Docker Compose for development and production, Caddy, monitoring, backups
site/       The public showcase page (GitHub Pages)
docs/       The plan, every design decision, and the operations guide
```

- **Release pipeline:** every push runs Go and frontend tests, lint and type checks, a production build, and security scans (govulncheck, gosec, npm audit, OWASP ZAP). The new version is then staged automatically on a copy of the latest production backup, with migrations and smoke tests. Production deploys only versions I approve with `make release`, with health checks and automatic rollback.
- **Operations:** nightly encrypted backups with a weekly automatic restore test, Prometheus, Grafana and Alertmanager with alerts as push notifications, and HTTPS through Caddy on a private Tailscale network.
- **Zero cost:** self-hosted, and only free tiers for anything external (for example the AI provider, through an OpenAI-compatible client).

[docs/PLAN.md](docs/PLAN.md) records every design decision and its reasoning. [docs/operations.md](docs/operations.md) is the runbook.

## Run it yourself

Requirements: Go (1.21+ fetches the pinned toolchain), Node 24 LTS (`frontend/.nvmrc`), Docker with Compose v2.

```bash
cp .env.example .env
make infra-up      # Postgres :5433, Redis :6379, Mailpit (email) http://localhost:8025
make migrate
make api           # http://localhost:8000/api/v1/health/ready
make worker        # background jobs: syncs, reminders, emails
make web           # http://localhost:3000
```

Or run everything in containers with `make up`. Run `make help` for all targets.

---

Designed and built by Siddharth. All rights reserved: you're welcome to read and learn from the code, but no license is granted to reuse it.
