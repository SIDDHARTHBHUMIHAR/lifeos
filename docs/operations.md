# LifeOS operations runbook

Production runs on this PC as the `lifeos-prod` Docker Compose project (`deploy/prod/`), with
Caddy on `127.0.0.1:8088` and Tailscale providing HTTPS (decision 26). Everything here is free.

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
2. **Secrets**: `make prod-init` writes `deploy/prod/.env` with generated passwords and keys,
   reusing the AI key from the dev `.env`. It never overwrites an existing file.
   Set `PUBLIC_URL` to `https://<this machine's MagicDNS name>`. The name is on the **Machines**
   page of the Tailscale admin console, e.g. `https://yourpc.tail1234.ts.net`. If Tailscale was
   already set up when you ran `make prod-init`, it's filled in for you.
3. **Start**: `make prod-up` builds and starts everything (first build ~5 minutes).
4. **Publish over HTTPS** (tailnet only, not the public internet):
   `sudo tailscale serve --bg 8088`. The setting persists across reboots. Check it with
   `tailscale serve status`.
5. Open `PUBLIC_URL` on any of your devices, create your account, then on your phone use
   **Add to Home Screen** and Settings → Notifications → **Turn on** for push.

The stack restarts by itself after a reboot: Docker starts at boot and every service uses
`restart: unless-stopped`.

## Everyday commands

| Task | Command |
| --- | --- |
| Status | `make prod-ps` |
| Logs (all / one service) | `make prod-logs` · `docker compose --env-file deploy/prod/.env -f deploy/prod/compose.yml logs -f api` |
| Update to the latest code | `git pull && make prod-up` (migrations run automatically before the API starts) |
| Stop / start | `make prod-down` · `make prod-up` (data is kept in Docker volumes) |
| Health | `curl -s localhost:8088/api/v1/health/ready` |

RAM is tight on this machine (~7 GB). Stop the development stack while production runs:
`docker compose -f deploy/docker-compose.yml stop`.

## Backups

- They run every night at **02:30** (`TZ` in `deploy/prod/.env`, default Asia/Kolkata) into
  `deploy/prod/backups/`:
  - `db/lifeos-YYYY-MM-DD.dump`: the last 7 days plus 4 Sundays are kept.
  - `uploads/`: uploaded documents. New files are added; nothing is ever deleted here.
- Back up now: `make prod-backup`.
- The `backup` service turns **unhealthy** after 26 hours without a good backup. Check it with
  `make prod-ps`.
- **Keep a copy off this machine.** A dead disk takes the backups with it. Copy
  `deploy/prod/backups/` **and** `deploy/prod/.env` somewhere else regularly (a USB drive, or a
  free cloud drive). Without `ENCRYPTION_KEYS` from `.env`, connected integrations (GitHub)
  can't be decrypted after a restore; everything else still restores.

### Restore

```
make prod-restore file=deploy/prod/backups/db/lifeos-2026-12-13.dump
```

This asks for confirmation. Then it stops the API and worker, replaces the database in one
transaction, copies back any uploaded files that are missing, and starts them again. Sign-in
sessions from the backup are restored too.

To restore onto a **new machine**: clone the repo, copy `deploy/prod/.env` and
`deploy/prod/backups/` back, run `make prod-up`, then `make prod-restore file=…`.

## Monitoring

- `make prod-monitoring-up` starts Prometheus and Grafana (~400 MB RAM). `make prod-monitoring-down`
  stops them; the history is kept.
- Grafana: `PUBLIC_URL/grafana/`, user `admin`, password `GRAFANA_ADMIN_PASSWORD` in
  `deploy/prod/.env`. Open the **LifeOS overview** dashboard: requests, 5xx rate, p95 latency,
  failed background jobs, memory.
- The metrics endpoints (`api:9090`, `worker:9090`) are only reachable inside Docker.

## Rotating secrets

| Secret | How | Effect |
| --- | --- | --- |
| `ENCRYPTION_KEYS` | Prepend a new key: `ENCRYPTION_KEYS=k2:$(openssl rand -base64 32),k1:<old>`, then `make prod-up` | New secrets use k2 and old ones still decrypt with k1. Remove k1 only after every integration has been reconnected. |
| `POSTGRES_PASSWORD` | `ALTER USER lifeos PASSWORD '…'` in psql, update `.env`, `make prod-up` | None. |
| `REDIS_PASSWORD` | Update `.env`, `make prod-up` | Queued jobs survive. |
| `AI_API_KEY` | New key at console.groq.com, update `.env`, `make prod-up` | None. |
| `VAPID_*` | `make vapid-keys`, update `.env`, `make prod-up` | Existing push subscriptions stop working. Turn push off and on again on each device. |
| `GRAFANA_ADMIN_PASSWORD` | Change it in Grafana (Profile → Change password), or reset the `grafanadata` volume | None. |

## Troubleshooting

- **Site doesn't load on the phone**: the phone must be connected to Tailscale. Run
  `tailscale serve status` on this PC and check that `make prod-ps` shows everything running.
- **API won't start, "unsafe production configuration"**: `.env` has a dev key, an insecure
  cookie setting or a non-https `PUBLIC_URL`. The message lists which.
- **Disk almost full** (this machine's disk is small): `docker image prune -f && docker builder prune -f`.
  Logs are rotated at 3×10 MB per container.
- **"AI is busy"**: Groq's free tier allows about 8k tokens per minute. Wait a minute.
- **Changed the Caddyfile**: `make prod-up` restarts Caddy to apply it.
