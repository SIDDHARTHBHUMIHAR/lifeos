# LifeOS operations runbook

Production runs on this PC as the `lifeos-prod` Docker Compose project from its own checkout,
**`~/lifeos-prod`** (separate from the development working tree), with Caddy on `127.0.0.1:8088`
and Tailscale providing HTTPS (decision 26). New commits on `main` deploy themselves once CI is
green (decision 27). Everything here is free. The `make prod-*` commands below work from the
development checkout and act on `~/lifeos-prod`.

```
phone / laptop ──HTTPS──▶ Tailscale (yourpc.tailnet.ts.net) ──▶ Caddy :8088 ─┬─ /api/* ▶ api
                                                                              └─ /*     ▶ web
postgres · redis · worker · backup (nightly) · [prometheus · grafana: optional]
```

## First-time setup

1. **Tailscale** (once per machine and device)
   - `curl -fsSL https://tailscale.com/install.sh | sh` then `sudo tailscale up`, and log in.
   - In <https://login.tailscale.com/admin/dns>: enable **MagicDNS** and **HTTPS Certificates**.
   - Install the Tailscale app on your phone and sign in with the same account.
2. **Install**: `make prod-init` runs `~/lifeos-prod/deploy/prod/lifeos install`, which writes `.env` with generated passwords and keys,
   reusing the AI key from the dev `.env`. It never overwrites an existing file.
   Set `PUBLIC_URL` to `https://<this machine's MagicDNS name>`. The name is on the **Machines**
   page of the Tailscale admin console, e.g. `https://yourpc.tail1234.ts.net`. If Tailscale was
   already set up when you ran `make prod-init`, it's filled in for you.
3. **Start**: `make prod-deploy` pulls the images CI built for the newest green commit and starts everything (or `make prod-up` to build locally, ~5 minutes).
4. **Publish over HTTPS** (tailnet only, not the public internet):
   `sudo tailscale serve --bg 8088`. The setting persists across reboots. Check it with
   `tailscale serve status`.
5. Open `PUBLIC_URL` on any of your devices, create your account, then on your phone use
   **Add to Home Screen** and Settings → Notifications → **Turn on** for push.

The stack restarts by itself after a reboot: Docker starts at boot and every service uses
`restart: unless-stopped`.

## Deployments: staging, then your approval

1. **CI.** Pushing to `main` runs every check. Only then are the `lifeos-api`, `lifeos-web` and
   `lifeos-backup` images published, tagged `sha-<commit>`.
2. **Staging, automatic.** Within 5 minutes, cron runs `autodeploy.sh` on this PC. It starts the
   newest published commit as a throwaway **`lifeos-staging`** stack:
   - It restores a **copy of the latest production backup**, so database migrations run against
     real data.
   - It starts everything except the worker, with fresh keys: no production encryption key and no
     push, email or AI keys. It can't sync integrations or notify anyone.
   - Smoke tests run: login page, manifest, sign-up, create a task, read tasks, calendar, money,
     notes, Insights and export, then delete the account.
   - The stack is deleted. The result is written to `.staging/<commit>`; `make staging-status`
     shows recent ones. A failure raises the **StagingFailed** alert.
3. **Release, your approval.** `make release` (from the dev checkout, on an up-to-date `main`)
   refuses unless the commit passed staging. It then asks for confirmation and pushes a version
   tag (next patch version, or `make release VERSION=v1.4.0`). On the next run, production
   deploys **exactly the images staging tested**, then waits for the health check. If the check
   fails it **rolls back**, and that release isn't retried.

- Production never moves to an older commit than the one it runs.
- What's running: `cat ~/lifeos-prod/deploy/prod/.deployed-version`. History:
  `~/lifeos-prod/deploy/prod/deploy.log`.
- Run the deployer now instead of waiting: `make prod-deploy`. Pause it: comment out the line in
  `crontab -e`.
- Database migrations run forward only, so keep them backward compatible for one release (add
  columns and tables first, remove old ones in a later release). A rollback only swaps the app.
- Staging needs about 700 MB of free memory; when there's less, it's postponed to a later run.

One-time setup (already done on this PC):

1. A **fine-grained token** (GitHub → Settings → Developer settings → Fine-grained tokens):
   repository access *only* `lifeos`; permissions *Contents: read* and *Actions: read*. Save it
   to `~/lifeos-prod/deploy/prod/.deploy-token` (mode 600).
2. A **classic token** with only `read:packages`, then `docker login ghcr.io -u <github user>`
   with it as the password (the registry doesn't accept fine-grained tokens).
3. Cron: `*/5 * * * * ~/lifeos-prod/deploy/prod/autodeploy.sh >> ~/lifeos-prod/deploy/prod/deploy.log 2>&1`.

## Everyday commands

| Task | Command |
| --- | --- |
| Status | `make prod-ps` |
| Logs (all / one service) | `make prod-logs` · `docker compose --env-file deploy/prod/.env -f deploy/prod/compose.yml logs -f api` |
| Update to the latest code | automatic (see Deployments); `make prod-deploy` to do it now |
| Build locally instead of using CI images | `make prod-up` (builds the commit checked out in `~/lifeos-prod`) |
| Stop / start | `make prod-down` · `make prod-restart` (data is kept in Docker volumes) |
| Apply `.env` changes | `make prod-restart` (keeps the deployed release) |
| Health | `curl -s localhost:8088/api/v1/health/ready` |

RAM is tight on this machine (~7 GB). Stop the development stack while production runs:
`docker compose -f deploy/docker-compose.yml stop`.

## Backups

**Recovery targets (SOP §17):**
- **RPO 24 hours:** at most one day of data is lost, since a backup runs nightly.
- **RTO 30 minutes:** time to be running again on this machine from the latest backup, including
  the restore. On a new machine, add the time to install Docker.

- **Every night at 02:30** (`TZ` in `.env`), the `backup` service writes to
  `~/lifeos-prod/deploy/prod/backups/`. Everything is **encrypted with age** to
  `BACKUP_RECIPIENT` (a public key), so the backup files alone reveal nothing:
  - `db/lifeos-YYYY-MM-DD.dump.age`: the last 7 days plus 4 Sundays are kept.
  - `uploads.age/`: uploaded documents. New files are added; nothing is ever deleted here.
- **Every Sunday at 03:30** a **restore test** decrypts the newest dump, restores it into a
  throwaway database, counts rows and drops it. The result is in `backups/last-restore-test`.
- The `backup` service turns **unhealthy** when there's been no good backup for 26 hours or the
  last restore test failed. Check it with `make prod-ps`.
- Back up now: `make prod-backup`. Test a restore now:
  `docker compose --env-file ~/lifeos-prod/deploy/prod/.env -f ~/lifeos-prod/deploy/prod/compose.yml exec backup restore-test.sh`.
- **Keep a copy off this machine.** Copy `backups/` **and** `.env` (it holds `BACKUP_IDENTITY`,
  the private key) somewhere else regularly, and keep the two in **different** places. Without
  `BACKUP_IDENTITY` the backups can't be decrypted. Without `ENCRYPTION_KEYS`, connected
  integrations can't be read after a restore.

### Restore

```
make prod-restore file=~/lifeos-prod/deploy/prod/backups/db/lifeos-2026-12-13.dump.age
```

This asks for confirmation. Then it stops the API and worker, decrypts the dump inside the
backup container (no plain copy is written to disk), replaces the database in one transaction,
decrypts any missing uploaded files back, and starts the API and worker again. Older unencrypted
`.dump` files restore the same way.

To restore onto a **new machine**: clone the repo, copy `.env` back, run `make prod-deploy`,
copy `backups/` back, then `make prod-restore file=…`.

## Monitoring and alerts

- `make prod-monitoring-up` starts Prometheus, Alertmanager, node-exporter and Grafana (about
  450 MB of RAM). `make prod-monitoring-down` stops them; the history is kept. **Alerts only
  work while monitoring is running.**
- **Alerts come to you as notifications.** Prometheus evaluates `deploy/prod/monitoring/alerts.yml`,
  Alertmanager posts firing and resolved alerts to the API's internal webhook (authenticated with
  `ALERT_WEBHOOK_TOKEN`), and the owner gets a **System alerts** notification: push on the phone,
  email and in-app. Owners are `OWNER_EMAILS`, or the first account if that's empty.
- **What's alerted:**
  - API or worker down
  - Postgres or Redis unreachable
  - over 5% server errors, or slow responses
  - background jobs failing, dead letters, or a queue backlog
  - an integration failing for an hour
  - an outside service failing (GitHub, LeetCode, AI, push)
  - notification delivery failing
  - **no backup for 26 hours**, or a **failed restore test**
  - **disk under 10% free**, or memory nearly exhausted
- **Error tracking:** server errors, panics, failed background jobs and browser errors are
  grouped, with ids and emails removed, under **Settings → System** (owners only). The same page
  shows the running version.
- Grafana: `PUBLIC_URL/grafana/`, user `admin`, password `GRAFANA_ADMIN_PASSWORD`. The
  **LifeOS overview** dashboard shows requests, the 5xx rate, p95 latency, failed jobs and memory.
- All metrics (`api:9090`, `worker:9090`, `node-exporter:9100`) and the webhook are only
  reachable inside Docker.

## Semantic search

- The `embeddings` service runs a small local model (BAAI/bge-small-en-v1.5, about 350 MB of
  memory). The model is downloaded once (about 130 MB) into the `embedmodels` volume.
- The worker indexes new and changed notes, bookmarks, learning items and documents every
  2 minutes. Indexed text never leaves this PC. Knowledge search shows how many items are
  indexed so far.
- If the service is down, search keeps working by words only.
- To turn it off and free the memory: set `EMBED_URL=` in `.env`, run `make prod-restart`, then
  `docker compose -p lifeos-prod stop embeddings`.
- "Summarize with AI" on a document sends its text (up to about 12,000 characters) to the AI
  provider (Groq). Nothing is sent unless you click it. Scanned PDFs (images only) have no
  text to read.

## Fitness (Apple Health)

- Data arrives from an iPhone Shortcut (setup steps: Fitness → iPhone setup). It posts to
  `/api/v1/fitness/import` with a personal access token; the iPhone needs Tailscale connected.
- "Last data received" on the Fitness page and each token's "used …" show whether it's working.
- A lost phone: delete its token on the Fitness page; the Shortcut stops working at once.
- Running the Shortcut by hand with **Show Result** shows what was saved and which fields
  were ignored or rejected.

## Drop

- Settings in `.env`: `DROP_MAX_FILE_MB` (200), `DROP_QUOTA_MB` (3072), `DROP_TTL_DAYS` (7); apply
  with `make prod-restart`. Caddy accepts up to 1 GB per request on `/api/v1/drops`.
- Files live in the `uploads` volume next to documents (and are in backups while they exist);
  the worker deletes expired drops hourly.
- Phone setup is on the Drop page (Phone setup). A lost iPhone: delete its token there.

## Rotating secrets

| Secret | How | Effect |
| --- | --- | --- |
| `ENCRYPTION_KEYS` | Prepend a new key: `ENCRYPTION_KEYS=k2:$(openssl rand -base64 32),k1:<old>`, then `make prod-restart` | New secrets use k2 and old ones still decrypt with k1. Remove k1 only after every integration has been reconnected. |
| `POSTGRES_PASSWORD` | `ALTER USER lifeos PASSWORD '…'` in psql, update `.env`, `make prod-restart` | None. |
| `REDIS_PASSWORD` | Update `.env`, `make prod-restart` | Queued jobs survive. |
| `AI_API_KEY` | New key at console.groq.com, update `.env`, `make prod-restart` | None. |
| `VAPID_*` | `make vapid-keys`, update `.env`, `make prod-restart` | Existing push subscriptions stop working. Turn push off and on again on each device. |
| `GRAFANA_ADMIN_PASSWORD` | Change it in Grafana (Profile → Change password), or reset the `grafanadata` volume | None. |

## Troubleshooting

- **Site doesn't load on the phone**: the phone must be connected to Tailscale. Run
  `tailscale serve status` on this PC and check that `make prod-ps` shows everything running.
- **API won't start, "unsafe production configuration"**: `.env` has a dev key, an insecure
  cookie setting or a non-https `PUBLIC_URL`. The message lists which.
- **Disk almost full** (this machine's disk is small): `docker image prune -f && docker builder prune -f`.
  Logs are rotated at 3×10 MB per container.
- **"AI is busy"**: Groq's free tier allows about 8k tokens per minute. Wait a minute.
- **Changed the Caddyfile**: commit it; the next deploy restarts Caddy (or `make prod-restart`).
